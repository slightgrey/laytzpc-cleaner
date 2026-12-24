package helper

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/testutil"
	"laytzpc-cleaner/internal/updates"
	"laytzpc-cleaner/internal/winapi"
)

const cl = testutil.Cluster

var both = []string{"windows-temp", "windows-update"}

// services is a pretend service manager. Tests never control real ones.
type services map[string]updates.State

func (s services) State(name string) (updates.State, error) { return s[name], nil }
func (s services) Stop(name string) error                   { s[name] = updates.Stopped; return nil }
func (s services) Start(name string) error                  { s[name] = updates.Running; return nil }

type world struct {
	windows  string // a pretend Windows folder
	services services
	engine   *cleaner.Engine
	client   *Client
	served   chan struct{} // closed when the helper is done
	lines    []logger.Entry
	save     func(logger.Entry) error
}

func engineFor(t testing.TB, folder string, s services) *cleaner.Engine {
	t.Helper()
	cache := &updates.Cache{Services: s, Programs: func() (map[string]bool, error) { return nil, nil },
		RestartPending: func() (bool, error) { return false, nil }, Wait: time.Second, Poll: time.Millisecond}
	e, err := NewEngine(func() (string, error) { return folder, nil }, map[string]cleaner.Preparation{"windows-update": cache})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// connect joins two ends of a real pipe within this process.
func connect(t *testing.T) (app, helper *os.File) {
	t.Helper()
	l, err := listen()
	if err != nil {
		t.Fatal(err)
	}
	type end struct {
		f   *os.File
		err error
	}
	dialled := make(chan end)
	go func() {
		f, err := dial(l.name, uint32(os.Getpid()))
		dialled <- end{f, err}
	}()
	app, err = l.accept(self(t), 5*time.Second)
	d := <-dialled
	if err != nil || d.err != nil {
		t.Fatal(err, d.err)
	}
	return app, d.f
}

func self(t testing.TB) windows.Handle {
	t.Helper()
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
	return h
}

func newWorld(t *testing.T, idle time.Duration) *world {
	t.Helper()
	w := &world{windows: testutil.Folder(t, testutil.Dir(t), "Windows"), services: services{"wuauserv": updates.Running, "bits": updates.Stopped}, served: make(chan struct{})}
	testutil.Folder(t, w.windows, "Temp")
	testutil.Folder(t, w.windows, "SoftwareDistribution", "Download")
	w.engine = engineFor(t, w.windows, w.services)
	app, other := connect(t)
	w.client = NewClient(app)
	go func() {
		Serve(context.Background(), other, w.engine, idle)
		close(w.served)
	}()
	t.Cleanup(func() { w.client.Close(); <-w.served })
	return w
}

func (w *world) old(t *testing.T, parts ...string) string {
	t.Helper()
	path := testutil.File(t, cl, append([]string{w.windows}, parts...)...)
	testutil.Age(t, path, 100, 100)
	return path
}

func (w *world) scan(t *testing.T, ids ...string) (string, []Found) {
	t.Helper()
	id, found, err := w.client.Scan(context.Background(), ids, nil, nil)
	if err != nil || len(id) != 32 {
		t.Fatalf("got %q, %v", id, err)
	}
	return id, found
}

func (w *world) clean(ctx context.Context, snapshot string, excludes []string, ids ...string) (*Results, error) {
	return w.client.Clean(ctx, snapshot, ids, excludes, nil, func(e logger.Entry) error {
		w.lines = append(w.lines, e)
		if w.save != nil {
			return w.save(e)
		}
		return nil
	})
}

func (w *world) closes(t *testing.T) {
	t.Helper()
	select {
	case <-w.served:
	case <-time.After(5 * time.Second):
		t.Fatal("the helper is still running")
	}
}

func (w *world) restored(t *testing.T) {
	t.Helper()
	if w.services["wuauserv"] != updates.Running || w.services["bits"] != updates.Stopped {
		t.Errorf("services were left as %v", w.services)
	}
}

func kept(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if !testutil.Exists(p) {
			t.Errorf("%s should still be there", p)
		}
	}
}

func TestScanAndClean(t *testing.T) {
	w := newWorld(t, time.Minute)
	a, b := w.old(t, "Temp", "a.tmp"), testutil.File(t, 2*cl, w.windows, "SoftwareDistribution", "Download", "x", "b.cab")
	recent := testutil.File(t, cl, w.windows, "Temp", "recent.tmp")
	other := w.old(t, "SoftwareDistribution", "DataStore", "store.edb")
	system := w.old(t, "System32", "x.dll")
	id, found := w.scan(t, both...)
	if len(found) != 2 || found[0].Files != 1 || found[1].Files != 1 || found[1].Size != 2*cl {
		t.Fatalf("got %+v", found)
	}
	files, total, err := w.client.Files(id, "windows-temp", 0, 10)
	if err != nil || total != 1 || files[0] != (File{a, cl}) {
		t.Fatalf("got %+v, %v", files, err)
	}
	stopped := false
	w.save = func(e logger.Entry) error {
		stopped = stopped || (e.Path == b && w.services["wuauserv"] == updates.Stopped)
		return nil
	}
	r, err := w.clean(context.Background(), id, nil, both...)
	if err != nil || r.Reports[0].Freed != cl || r.Reports[1].Freed != 2*cl || r.Cancelled || r.Problem != "" {
		t.Fatalf("got %+v, %v", r, err)
	}
	if testutil.Exists(a) || testutil.Exists(b) || !stopped {
		t.Error("both files should be gone, the second with the service stopped")
	}
	kept(t, recent, other, system)
	if len(w.lines) != 3 || w.lines[0].Path != a || w.lines[0].Result != logger.Deleted { // two files and a folder
		t.Errorf("got lines %+v", w.lines)
	}
	w.closes(t)
	w.restored(t)
	if _, _, err := w.client.Files(id, "windows-temp", 0, 10); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
}

func TestUnknownRequestsAreRefused(t *testing.T) {
	w := newWorld(t, time.Minute)
	a := w.old(t, "Temp", "a.tmp")
	ctx := context.Background()
	for _, ids := range [][]string{{}, {"user-temp"}, {"recycle-bin"}, {a}, {w.windows}, {"windows-temp", `..\x`}, {"WINDOWS-TEMP"}} {
		if _, _, err := w.client.Scan(ctx, ids, nil, nil); !errors.Is(err, ErrRefused) {
			t.Errorf("scan %q: got %v", ids, err)
		}
	}
	if _, _, err := w.client.Scan(ctx, both, []string{"relative"}, nil); !errors.Is(err, ErrRefused) {
		t.Errorf("unclear exclude list: got %v", err)
	}
	first, _ := w.scan(t, "windows-temp")
	second, _ := w.scan(t, "windows-temp")
	for name, id := range map[string]string{"empty": "", "made up": strings.Repeat("0", 32), "replaced": first, "a path": a} {
		if _, err := w.clean(ctx, id, nil, "windows-temp"); !errors.Is(err, ErrSnapshot) {
			t.Errorf("%s: got %v", name, err)
		}
		if _, _, err := w.client.Files(id, "windows-temp", 0, 1); !errors.Is(err, ErrSnapshot) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, ids := range [][]string{{}, {"windows-update"}, {a}, {"windows-temp", "windows-temp"}} {
		if _, err := w.clean(ctx, second, nil, ids...); !errors.Is(err, ErrRefused) {
			t.Errorf("clean %q: got %v", ids, err)
		}
	}
	kept(t, a)
	if len(w.lines) != 0 {
		t.Errorf("nothing should have been logged: %+v", w.lines)
	}
}

// A snapshot works once. After a cleanup the helper closes, so this asks the
// server directly.
func TestSnapshotWorksOnce(t *testing.T) {
	w := newWorld(t, time.Minute)
	w.old(t, "Temp", "a.tmp")
	s := &server{wire: wire{conn: pretend{}}, engine: w.engine, gone: context.Background(), acks: make(chan bool, 9), patience: time.Minute}
	own := *w.engine
	own.Excludes, own.Log = func() ([]string, error) { return nil, nil }, remoteLog{s}
	s.engine = &own
	s.acks <- true
	found, _ := s.scan(job{request{Categories: []string{"windows-temp"}}, context.Background()})
	ask := job{request{Snapshot: found.Snapshot, Categories: []string{"windows-temp"}}, context.Background()}
	if r, last := s.clean(ask); r.Kind != tellDone || !last || r.Reports[0].Removed != 1 {
		t.Fatalf("got %+v", r)
	}
	if r, _ := s.clean(ask); r.Code != codeSnapshot {
		t.Fatalf("got %+v", r)
	}
}

type pretend struct{}

func (pretend) Read([]byte) (int, error)    { return 0, io.EOF }
func (pretend) Write(p []byte) (int, error) { return len(p), nil }
func (pretend) Close() error                { return nil }

func TestBadMessagesEndTheConnection(t *testing.T) {
	message := func(text string) []byte {
		return append(binary.LittleEndian.AppendUint32(nil, uint32(len(text))), text...)
	}
	for name, data := range map[string][]byte{
		"a path":         message(`{"kind":"clean","path":"C:\\x"}`),
		"unknown kind":   message(`{"kind":"delete"}`),
		"not JSON":       message(`hello`),
		"extra text":     message(`{"kind":"cancel"}{"kind":"cancel"}`),
		"far too long":   binary.LittleEndian.AppendUint32(nil, maxRequest+1),
		"huge length":    {255, 255, 255, 255},
		"unasked answer": nil,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, time.Minute)
			a := w.old(t, "Temp", "a.tmp")
			if data == nil {
				w.client.Close()
			} else if _, err := w.client.conn.Write(data); err != nil {
				t.Fatal(err)
			}
			w.closes(t)
			kept(t, a)
		})
	}
}

func TestExcludeListIsApplied(t *testing.T) {
	w := newWorld(t, time.Minute)
	a, b, c := w.old(t, "Temp", "a.tmp"), w.old(t, "Temp", "b.tmp"), w.old(t, "Temp", "c.tmp")
	id, found, err := w.client.Scan(context.Background(), []string{"windows-temp"}, []string{a}, nil)
	if err != nil || found[0].Files != 2 {
		t.Fatalf("got %+v, %v", found, err)
	}
	r, err := w.clean(context.Background(), id, []string{a, b}, "windows-temp")
	if err != nil || r.Reports[0].Removed != 1 || r.Skipped["windows-temp"][0].Reason != safety.SkipExcluded {
		t.Fatalf("got %+v, %v", r, err)
	}
	kept(t, a, b)
	if testutil.Exists(c) {
		t.Error("the third file should be gone")
	}
}

// Rules 5 and 6 through the helper.
func TestSwappedFolder(t *testing.T) {
	w := newWorld(t, time.Minute)
	outside := testutil.Folder(t, filepath.Dir(w.windows), "Outside")
	precious := testutil.File(t, cl, outside, "a.tmp")
	testutil.Age(t, precious, 100, 100)
	inside := w.old(t, "Temp", "sub", "a.tmp")
	testutil.Junction(t, outside, filepath.Join(w.windows, "Temp", "link"))
	id, found := w.scan(t, "windows-temp")
	if found[0].Files != 1 {
		t.Fatalf("got %+v", found)
	}
	if err := os.Rename(filepath.Dir(inside), filepath.Join(w.windows, "moved")); err != nil {
		t.Fatal(err)
	}
	testutil.Junction(t, outside, filepath.Join(w.windows, "Temp", "sub"))
	r, err := w.clean(context.Background(), id, nil, "windows-temp")
	if err != nil || r.Reports[0].Removed != 0 {
		t.Fatalf("got %+v, %v", r, err)
	}
	kept(t, precious)
}

func TestLinkedWindowsFolderIsSkipped(t *testing.T) {
	w := newWorld(t, time.Minute)
	elsewhere := testutil.Folder(t, filepath.Dir(w.windows), "Elsewhere")
	precious := testutil.File(t, cl, elsewhere, "a.tmp")
	testutil.Age(t, precious, 100, 100)
	if err := os.Remove(filepath.Join(w.windows, "Temp")); err != nil {
		t.Fatal(err)
	}
	testutil.Junction(t, elsewhere, filepath.Join(w.windows, "Temp"))
	if _, found := w.scan(t, "windows-temp"); found[0].Files != 0 || len(found[0].Notes) != 1 {
		t.Fatalf("got %+v", found)
	}
}

func TestEnvironmentIsIgnored(t *testing.T) {
	before, err := winapi.WindowsFolder()
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t, time.Minute)
	a := w.old(t, "Temp", "a.tmp")
	fake := testutil.Folder(t, filepath.Dir(w.windows), "Fake")
	trap := testutil.File(t, cl, fake, "Temp", "trap.tmp")
	testutil.Age(t, trap, 100, 100)
	for _, name := range []string{"windir", "SystemRoot", "TEMP", "TMP", "LOCALAPPDATA", "ProgramData"} {
		t.Setenv(name, fake)
	}
	if now, err := winapi.WindowsFolder(); err != nil || now != before {
		t.Fatalf("the Windows folder changed to %q, %v", now, err)
	}
	id, found := w.scan(t, "windows-temp")
	files, _, err := w.client.Files(id, "windows-temp", 0, 10)
	if err != nil || found[0].Files != 1 || files[0].Path != a {
		t.Fatalf("got %+v, %v", files, err)
	}
}

func TestStopsWhenTheLogCannotBeWritten(t *testing.T) {
	w := newWorld(t, time.Minute)
	for _, name := range []string{"a.cab", "b.cab", "c.cab"} {
		w.old(t, "SoftwareDistribution", "Download", name)
	}
	id, _ := w.scan(t, "windows-update")
	w.save = func(logger.Entry) error { return errors.New("the drive is full") }
	r, err := w.clean(context.Background(), id, nil, "windows-update")
	if err != nil || r.Reports[0].Removed != 1 || !strings.Contains(r.Problem, "log") {
		t.Fatalf("got %+v, %v", r, err)
	}
	w.closes(t)
	w.restored(t)
}

func TestCancelPartway(t *testing.T) {
	w := newWorld(t, time.Minute)
	for i := range 200 {
		w.old(t, "SoftwareDistribution", "Download", strconv.Itoa(i)+".cab")
	}
	id, _ := w.scan(t, "windows-update")
	ctx, cancel := context.WithCancel(context.Background())
	w.save = func(logger.Entry) error {
		if len(w.lines) == 5 {
			cancel()
			time.Sleep(50 * time.Millisecond)
		}
		return nil
	}
	r, err := w.clean(ctx, id, nil, "windows-update")
	left, _ := os.ReadDir(filepath.Join(w.windows, "SoftwareDistribution", "Download"))
	if err != nil || !r.Cancelled || len(left) == 0 || int(r.Reports[0].Removed)+len(left) != 200 {
		t.Fatalf("got %+v, %v with %d left", r, err, len(left))
	}
	w.closes(t)
	w.restored(t)
}

// A cancel that arrives together with the request must not be missed.
func TestCancelAtOnce(t *testing.T) {
	w := newWorld(t, time.Minute)
	for i := range 300 {
		w.old(t, "Temp", strconv.Itoa(i)+".tmp")
	}
	id, _ := w.scan(t, "windows-temp")
	for _, r := range []request{{Kind: askClean, Snapshot: id, Categories: []string{"windows-temp"}}, {Kind: askCancel}} {
		if err := w.client.send(r); err != nil {
			t.Fatal(err)
		}
	}
	lines := 0
	for r := range w.client.replies {
		if r.Kind == tellEntry {
			lines++
			_ = w.client.send(request{Kind: askAck, Saved: true})
			continue
		}
		if r.Kind != tellDone || !r.Cancelled || lines > 100 {
			t.Fatalf("got %+v after %d files", r, lines)
		}
		break
	}
	w.closes(t)
}

func TestHangingAppDoesNotKeepServicesStopped(t *testing.T) {
	defer func(old time.Duration) { patience = old }(patience)
	patience = 200 * time.Millisecond
	w := newWorld(t, time.Minute)
	for i := range 3 {
		w.old(t, "SoftwareDistribution", "Download", strconv.Itoa(i)+".cab")
	}
	id, _ := w.scan(t, "windows-update")
	w.save = func(logger.Entry) error { time.Sleep(time.Second); return nil }
	if _, err := w.clean(context.Background(), id, nil, "windows-update"); !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v", err)
	}
	w.closes(t)
	w.restored(t)
	if left, _ := os.ReadDir(filepath.Join(w.windows, "SoftwareDistribution", "Download")); len(left) != 2 {
		t.Errorf("%d files left", len(left))
	}
}

func TestAppGoneWhileCleaning(t *testing.T) {
	w := newWorld(t, time.Minute)
	for i := range 50 {
		w.old(t, "SoftwareDistribution", "Download", strconv.Itoa(i)+".cab")
	}
	id, _ := w.scan(t, "windows-update")
	w.save = func(logger.Entry) error { w.client.conn.Close(); return nil }
	r, err := w.clean(context.Background(), id, nil, "windows-update")
	if !errors.Is(err, ErrClosed) || r.Reports[0].Removed != 1 {
		t.Fatalf("got %+v, %v", r, err)
	}
	w.closes(t)
	w.restored(t)
	if left, _ := os.ReadDir(filepath.Join(w.windows, "SoftwareDistribution", "Download")); len(left) != 49 {
		t.Errorf("%d files left", len(left))
	}
}

func TestClosesWhenIdle(t *testing.T) {
	w := newWorld(t, 100*time.Millisecond)
	w.closes(t)
	<-w.client.Done()
	if _, _, err := w.client.Scan(context.Background(), both, nil, nil); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
	if IdleLimit != 10*time.Minute {
		t.Error("the limit must be 10 minutes")
	}
}

func TestOnlyTheRightProgramsConnect(t *testing.T) {
	l, err := listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	name, _ := windows.UTF16PtrFromString(l.name)
	if h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX, 0, 1, 0, 0, 0, nil); err == nil {
		windows.CloseHandle(h)
		t.Error("another program could use the same pipe name")
	}
	// The app expects another process, so this one is turned away.
	child := start(t, "wait")
	accepted := make(chan error)
	go func() {
		_, err := l.accept(windows.Handle(child.handle), 10*time.Second)
		accepted <- err
	}()
	f, err := dial(l.name, uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Read(make([]byte, 1)); err == nil {
		t.Error("the wrong process stayed connected")
	}
	f.Close()
	if _, err := dial(l.name, uint32(os.Getpid())+4); err == nil {
		t.Error("the helper accepted a pipe of the wrong process")
	}
	child.cmd.Process.Kill()
	if err := <-accepted; err == nil {
		t.Error("accept must end when the helper does")
	}
	for _, bad := range []string{"", `\\.\pipe\other`, `\\server\pipe\laytzpc-cleaner-` + strings.Repeat("0", 32), l.name + `\x`} {
		if _, err := dial(bad, uint32(os.Getpid())); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestMainRefusesToRunAlone(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("this test needs a standard user")
	}
	// In a process of its own, because Main changes how libraries are loaded.
	if out, err := exec.Command(os.Args[0], "main", pipePrefix+strings.Repeat("0", 32), strconv.Itoa(os.Getpid())).CombinedOutput(); err == nil || !strings.Contains(string(out), "admin permission") {
		t.Errorf("got %q, %v", out, err)
	}
	if err := serveApp([]string{pipePrefix + strings.Repeat("0", 32), strconv.Itoa(os.Getpid())}, `C:\Windows\explorer.exe`, nil, 0); err == nil || !strings.Contains(err.Error(), "another program") {
		t.Errorf("got %v", err)
	}
}

type process struct {
	cmd    *exec.Cmd
	out    *bufio.Reader
	handle windows.Handle
}

// start runs this test program again in another role; see TestMain.
func start(t testing.TB, args ...string) *process {
	t.Helper()
	p := &process{cmd: exec.Command(os.Args[0], args...)}
	out, err := p.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p.out = bufio.NewReader(out)
	p.handle, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(p.cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.cmd.Process.Kill(); _ = p.cmd.Wait(); windows.CloseHandle(p.handle) })
	return p
}

// The app crashes while a real, separate helper process is waiting for it.
func TestHelperClosesWhenTheAppCrashes(t *testing.T) {
	folder := testutil.Folder(t, testutil.Dir(t), "Windows")
	testutil.Folder(t, folder, "Temp")
	app := start(t, "app", folder)
	line, err := app.out.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	id, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(line)
	}
	helper, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(id))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(helper)
	if e, _ := windows.WaitForSingleObject(helper, 200); e != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("the helper should wait for the app")
	}
	if err := app.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if e, _ := windows.WaitForSingleObject(helper, 5000); e != windows.WAIT_OBJECT_0 {
		t.Fatal("the helper is still running")
	}
}

func TestMain(m *testing.M) {
	roles := map[string]func([]string) error{
		"wait": func([]string) error { time.Sleep(time.Minute); return nil },
		"main": Main,
		"helper": func(args []string) error {
			engine, err := NewEngine(func() (string, error) { return args[0], nil }, nil)
			if err != nil {
				return err
			}
			return serveApp(args[1:], os.Args[0], engine, time.Minute)
		},
		"app": func(args []string) error {
			l, err := listen()
			if err != nil {
				return err
			}
			cmd := exec.Command(os.Args[0], "helper", args[0], l.name, strconv.Itoa(os.Getpid()))
			if err := cmd.Start(); err != nil {
				return err
			}
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
			if err != nil {
				return err
			}
			conn, err := l.accept(h, 5*time.Second)
			if err != nil {
				return err
			}
			if _, _, err := NewClient(conn).Scan(context.Background(), []string{"windows-temp"}, nil, nil); err != nil {
				return err
			}
			fmt.Println(cmd.Process.Pid)
			time.Sleep(time.Minute)
			return nil
		},
	}
	if len(os.Args) > 1 {
		if role := roles[os.Args[1]]; role != nil {
			if err := role(slices.Clone(os.Args[2:])); err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}
