package helper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// The two programs that work together. Both are in the same folder.
const (
	appProgram    = "laytzpc-cleaner.exe"
	helperProgram = "laytzpc-cleaner-helper.exe"
)

// Launch starts the helper, which makes Windows show its admin prompt, and
// connects to it. This file is the only one that starts a program as admin, and
// it can only start the helper.
func Launch() (*Client, error) {
	own, err := os.Executable()
	if err != nil {
		return nil, err
	}
	program := filepath.Join(filepath.Dir(own), helperProgram)
	if !winapi.Exists(program) {
		return nil, ErrMissing
	}
	l, err := listen()
	if err != nil {
		return nil, err
	}
	process, err := runAsAdmin(program, fmt.Sprintf("%s %d", l.name, os.Getpid()))
	if err != nil {
		l.close()
		return nil, err
	}
	defer windows.CloseHandle(process)
	conn, err := l.accept(process, 30*time.Second)
	if err != nil {
		l.close() // the helper closes by itself when it can't connect
		return nil, fmt.Errorf("the helper didn't connect: %v", err)
	}
	return NewClient(conn), nil
}

// executeInfo is SHELLEXECUTEINFOW from the Windows SDK, shellapi.h.
type executeInfo struct {
	Size       uint32
	Mask       uint32
	Window     windows.HWND
	Verb       *uint16
	File       *uint16
	Parameters *uint16
	Directory  *uint16
	Show       int32
	Instance   uintptr
	IDList     uintptr
	Class      *uint16
	ClassKey   uintptr
	HotKey     uint32
	Icon       uintptr
	Process    windows.Handle
}

var procShellExecute = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func runAsAdmin(program, parameters string) (windows.Handle, error) {
	const noCloseProcess, noAsync = 0x40, 0x100
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		return 0, err
	}
	info := executeInfo{Mask: noCloseProcess | noAsync, Window: windows.GetForegroundWindow()}
	info.Size = uint32(unsafe.Sizeof(info))
	for _, set := range []struct {
		to   **uint16
		text string
	}{{&info.Verb, "runas"}, {&info.File, program}, {&info.Parameters, parameters}, {&info.Directory, folder}} {
		if *set.to, err = windows.UTF16PtrFromString(set.text); err != nil {
			return 0, err
		}
	}
	err = winapi.WithCOM(func() error {
		if ok, _, err := procShellExecute.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
			return err
		}
		return nil
	})
	switch {
	case errors.Is(err, windows.ERROR_CANCELLED):
		return 0, ErrDeclined
	case err != nil:
		return 0, err
	case info.Process == 0:
		return 0, errors.New("Windows didn't say which program it started")
	}
	return info.Process, nil
}
