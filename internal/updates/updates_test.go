package updates

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// fake is a pretend service manager. Tests never control real services.
type fake struct {
	states  map[string]State
	log     []string
	noStop  string // this service refuses to stop
	slow    string // this one needs a few more checks before it has stopped
	checks  int
	noStart string
	onStop  func()
}

func (f *fake) State(name string) (State, error) {
	if name == f.slow && f.states[name] == Changing {
		if f.checks++; f.checks > 5 {
			f.states[name] = Stopped
		}
	}
	return f.states[name], nil
}
func (f *fake) Stop(name string) error {
	f.log = append(f.log, "stop "+name)
	if f.onStop != nil {
		f.onStop()
	}
	switch name {
	case f.noStop:
		return errors.New("no")
	case f.slow:
		f.states[name] = Changing
	default:
		f.states[name] = Stopped
	}
	return nil
}
func (f *fake) Start(name string) error {
	f.log = append(f.log, "start "+name)
	if name == f.noStart {
		return errors.New("no")
	}
	f.states[name] = Running
	return nil
}

func cache(f *fake) (*Cache, map[string]bool, *bool) {
	programs, restart := map[string]bool{}, false
	return &Cache{Services: f, Programs: func() (map[string]bool, error) { return programs, nil },
		RestartPending: func() (bool, error) { return restart, nil }, Wait: 30 * time.Millisecond, Poll: time.Millisecond}, programs, &restart
}

func TestServicesReturnToTheirState(t *testing.T) {
	for name, c := range map[string]struct {
		before map[string]State
		log    []string
	}{
		"both running": {map[string]State{"wuauserv": Running, "bits": Running}, []string{"stop wuauserv", "stop bits", "start bits", "start wuauserv"}},
		"one running":  {map[string]State{"wuauserv": Running, "bits": Stopped}, []string{"stop wuauserv", "start wuauserv"}},
		"none running": {map[string]State{"wuauserv": Stopped, "bits": Stopped}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			want := map[string]State{"wuauserv": c.before["wuauserv"], "bits": c.before["bits"]}
			f := &fake{states: c.before}
			cache, _, _ := cache(f)
			end, reason := cache.Begin(context.Background())
			if reason != "" || f.states["wuauserv"] != Stopped || f.states["bits"] != Stopped {
				t.Fatalf("got %q, %v", reason, f.states)
			}
			if problem := end(); problem != "" {
				t.Fatal(problem)
			}
			if f.states["wuauserv"] != want["wuauserv"] || f.states["bits"] != want["bits"] || !slices.Equal(f.log, c.log) {
				t.Fatalf("ended with %v after %v", f.states, f.log)
			}
		})
	}
}

func TestNothingIsLeftStoppedAfterAFailure(t *testing.T) {
	running := func() map[string]State { return map[string]State{"wuauserv": Running, "bits": Running} }
	for name, setup := range map[string]func(*fake, map[string]bool, context.CancelFunc) string{
		"second service refuses": func(f *fake, _ map[string]bool, _ context.CancelFunc) string { f.noStop = "bits"; return reasonService },
		"update starts meanwhile": func(f *fake, programs map[string]bool, _ context.CancelFunc) string {
			f.onStop = func() { programs["tiworker.exe"] = true }
			return reasonBusy
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fake{states: running()}
			c, programs, _ := cache(f)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := setup(f, programs, cancel)
			if end, reason := c.Begin(ctx); end != nil || reason != want {
				t.Fatalf("got %q", reason)
			}
			if f.states["wuauserv"] != Running || f.states["bits"] != Running {
				t.Fatalf("ended with %v", f.states)
			}
		})
	}
	t.Run("cancelled while a service stops", func(t *testing.T) {
		f := &fake{states: running(), slow: "bits"}
		c, _, _ := cache(f)
		c.Wait = 5 * time.Second
		ctx, cancel := context.WithCancel(context.Background())
		f.onStop = func() {
			if f.states["wuauserv"] == Stopped {
				cancel()
			}
		}
		_, reason := c.Begin(ctx)
		if f.states["wuauserv"] != Running || f.states["bits"] != Running {
			t.Fatalf("ended with %v, %q", f.states, reason)
		}
	})
}

func TestFailedRestartIsReported(t *testing.T) {
	f := &fake{states: map[string]State{"wuauserv": Running, "bits": Running}, noStart: "bits"}
	c, _, _ := cache(f)
	end, _ := c.Begin(context.Background())
	if problem := end(); problem == "" {
		t.Fatal("the user must be told")
	}
	if f.states["wuauserv"] != Running {
		t.Fatal("the other service should still be started")
	}
}

func TestReady(t *testing.T) {
	c, programs, restart := cache(&fake{states: map[string]State{}})
	if reason := c.Ready(); reason != "" {
		t.Fatal(reason)
	}
	programs["tiworker.exe"] = true
	if c.Ready() != reasonBusy {
		t.Error("an installer is running")
	}
	*restart = true
	if c.Ready() != reasonRestart {
		t.Error("a restart is pending")
	}
	c.RestartPending = func() (bool, error) { return false, errors.New("no") }
	if c.Ready() != reasonUnknown {
		t.Error("an unknown state must block the cleanup")
	}
}

// This only reads the state of real services.
func TestRealServicesCanBeRead(t *testing.T) {
	for _, name := range append(slices.Clone(needed), "no-such-service") {
		if _, err := (manager{}).State(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := restartPending(); err != nil {
		t.Error(err)
	}
}
