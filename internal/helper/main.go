package helper

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/updates"
	"laytzpc-cleaner/internal/winapi"
)

// Main runs the helper program. It does nothing unless the app started it.
func Main(args []string) error {
	// Never load a library from the program's own folder.
	if err := windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
		return err
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("admin permission is needed")
	}
	own, err := os.Executable()
	if err != nil {
		return err
	}
	engine, err := NewEngine(winapi.WindowsFolder, map[string]cleaner.Preparation{"windows-update": updates.ThisPC()})
	if err != nil {
		return err
	}
	return serveApp(args, filepath.Join(filepath.Dir(own), appProgram), engine, IdleLimit)
}

// serveApp connects to the app that started this process, if it is the
// expected program, and works for it until it is done or gone.
func serveApp(args []string, program string, engine *cleaner.Engine, idle time.Duration) error {
	if len(args) != 2 {
		return errors.New("this program is started by the app")
	}
	id, err := strconv.ParseUint(args[1], 10, 32)
	if err != nil {
		return err
	}
	// Holding the process open means that its ID can't be given to another one.
	app, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(id))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(app)
	if err := checkApp(app, program); err != nil {
		return err
	}
	conn, err := dial(args[0], uint32(id))
	if err != nil {
		return err
	}
	Serve(untilExit(app), conn, engine, idle)
	return nil
}

// checkApp confirms which program a process runs.
func checkApp(process windows.Handle, want string) error {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(process, 0, &buf[0], &size); err != nil {
		return err
	}
	got, err := winapi.RealPath(windows.UTF16ToString(buf[:size]))
	if err != nil {
		return err
	}
	want, err = winapi.RealPath(want)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return errors.New("started by another program")
	}
	return nil
}
