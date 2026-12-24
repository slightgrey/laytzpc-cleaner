// Package updates makes it safe to clean the Windows Update cache: it checks
// that no update is in progress, and stops and restores the needed services.
package updates

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// State is what a Windows service is doing.
type State int

const (
	Stopped State = iota
	Running
	Changing // starting, stopping or paused
)

// Services controls Windows services. Tests use a fake one.
type Services interface {
	State(name string) (State, error)
	Stop(name string) error // asks the service to stop, without waiting
	Start(name string) error
}

// The services that use the update cache, in the order they are stopped.
var needed = []string{"wuauserv", "bits"}

// Programs that only run while Windows installs something.
var installers = []string{"tiworker.exe", "trustedinstaller.exe", "setuphost.exe", "windowsupdatebox.exe"}

// Cache guards the cleanup of the update cache.
type Cache struct {
	Services       Services
	Programs       func() (map[string]bool, error) // running programs, in lower case
	RestartPending func() (bool, error)
	Wait           time.Duration // for a service to stop or start
	Poll           time.Duration
}

// Reasons for leaving the cache alone.
const (
	reasonRestart = "Windows needs a restart to finish an update, so this was skipped. Restart the PC, then check again."
	reasonBusy    = "Windows is installing an update, so this was skipped. Try again when it's done."
	reasonUnknown = "Windows couldn't say whether an update is in progress, so this was skipped."
	reasonService = "The Windows Update service couldn't be stopped, so this was skipped. Try again later."
	reasonCancel  = "You cancelled the cleanup."
)

// Ready returns why the cache can't be cleaned now, or "".
func (c *Cache) Ready() string {
	pending, err := c.RestartPending()
	if err != nil {
		return reasonUnknown
	}
	if pending {
		return reasonRestart
	}
	programs, err := c.Programs()
	if err != nil {
		return reasonUnknown
	}
	if slices.ContainsFunc(installers, func(name string) bool { return programs[name] }) {
		return reasonBusy
	}
	return ""
}

// Begin stops the services that are running. If it can't, it puts them back and
// returns a reason. Otherwise end must be called; it starts them again and
// returns a message if that failed.
func (c *Cache) Begin(ctx context.Context) (end func() string, reason string) {
	var stopped []string
	restore := func() string {
		var failed []string
		for _, name := range slices.Backward(stopped) {
			if err := c.start(name); err != nil {
				failed = append(failed, name)
			}
		}
		if len(failed) > 0 {
			return "Windows didn't start these services again: " + strings.Join(failed, ", ") + ". Restart the PC to fix this."
		}
		return ""
	}
	give := func(reason string) (func() string, string) {
		if problem := restore(); problem != "" {
			reason += " " + problem
		}
		return nil, reason
	}
	for _, name := range needed {
		state, err := c.Services.State(name)
		switch {
		case err != nil || state == Changing:
			return give(reasonService)
		case state == Stopped:
			continue
		}
		stopped = append(stopped, name) // also if stopping only half works
		if err := c.Services.Stop(name); err != nil {
			return give(reasonService)
		}
		if err := c.wait(ctx, name, Stopped); err != nil {
			if ctx.Err() != nil {
				return give(reasonCancel)
			}
			return give(reasonService)
		}
	}
	// An update may have started while the services were stopping.
	if reason := c.Ready(); reason != "" {
		return give(reason)
	}
	return restore, ""
}

// start brings a service back, whatever state it is in now.
func (c *Cache) start(name string) error {
	// It may still be busy stopping, and can't be started until that is done.
	_ = c.settle(name)
	state, err := c.Services.State(name)
	if err != nil {
		return err
	}
	if state == Running {
		return nil
	}
	if err := c.Services.Start(name); err != nil {
		return err
	}
	return c.wait(context.Background(), name, Running)
}

var errTimeout = errors.New("the service took too long")

func (c *Cache) settle(name string) error {
	return c.poll(context.Background(), name, func(s State) bool { return s != Changing })
}

func (c *Cache) wait(ctx context.Context, name string, want State) error {
	return c.poll(ctx, name, func(s State) bool { return s == want })
}

func (c *Cache) poll(ctx context.Context, name string, done func(State) bool) error {
	limit := time.Now().Add(c.Wait)
	for {
		state, err := c.Services.State(name)
		if err != nil {
			return err
		}
		if done(state) {
			return nil
		}
		if time.Now().After(limit) {
			return errTimeout
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.Poll):
		}
	}
}
