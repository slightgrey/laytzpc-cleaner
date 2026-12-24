// Package launch starts things outside this app. It is the only package that
// may, and it can only start the admin helper, a checked installer, and the web
// pages listed here.
package launch

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/appinfo"
	"laytzpc-cleaner/internal/winapi"
)

var (
	// ErrDeclined means that the user said no to the Windows admin prompt.
	ErrDeclined = errors.New("the admin prompt was declined")
	// ErrMissing means that the program isn't there.
	ErrMissing = errors.New("the program is missing")
	// ErrChanged means that a file isn't the one that was checked before.
	ErrChanged = errors.New("the file changed after it was checked")
)

// HelperProgram is the admin helper, which sits next to the app.
const HelperProgram = appinfo.ID + "-helper.exe"

// Page is a web page that the app can open in the user's browser.
type Page struct{ address string }

// The only pages there are.
var (
	Releases = Page{appinfo.ReleasesPage}
	WebView2 = Page{"https://developer.microsoft.com/microsoft-edge/webview2/consumer/"}
)

// Open shows the page in the user's browser.
func (p Page) Open() error {
	if p.address == "" {
		return ErrMissing
	}
	process, err := start("open", p.address, "")
	windows.CloseHandle(process)
	return err
}

// Helper starts the admin helper. Windows shows its admin prompt first.
func Helper(parameters string) (windows.Handle, error) {
	own, err := os.Executable()
	if err != nil {
		return 0, err
	}
	program := filepath.Join(filepath.Dir(own), HelperProgram)
	if !winapi.Exists(program) {
		return 0, ErrMissing
	}
	process, err := start("runas", program, parameters)
	if err == nil && process == 0 {
		err = errors.New("Windows didn't say which program it started")
	}
	return process, err
}

// Installer starts a downloaded installer if its contents are exactly what was
// checked. The file stays locked in between, so that nothing can swap it.
func Installer(path string, sum [sha256.Size]byte) error {
	h, err := lock(path, sum)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	process, err := start("runas", path, "")
	windows.CloseHandle(process)
	return err
}

// lock opens a file so that no other program can change, rename or delete it,
// and then checks its contents.
func lock(path string, sum [sha256.Size]byte) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(winapi.ExtendedPath(path))
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	hash := sha256.New()
	if _, err = io.Copy(hash, reader(h)); err == nil && [sha256.Size]byte(hash.Sum(nil)) != sum {
		err = ErrChanged
	}
	if err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

// reader reads an open file without taking over closing it.
type reader windows.Handle

func (r reader) Read(p []byte) (int, error) {
	n, err := windows.Read(windows.Handle(r), p)
	if n == 0 && err == nil && len(p) > 0 {
		return 0, io.EOF
	}
	return max(n, 0), err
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

// start returns the new process, or 0 if Windows used one that was running.
func start(verb, file, parameters string) (windows.Handle, error) {
	const noCloseProcess, noAsync, normal = 0x40, 0x100, 1
	folder, err := windows.GetSystemDirectory()
	if err != nil {
		return 0, err
	}
	info := executeInfo{Mask: noCloseProcess | noAsync, Window: windows.GetForegroundWindow(), Show: normal}
	info.Size = uint32(unsafe.Sizeof(info))
	for _, set := range []struct {
		to   **uint16
		text string
	}{{&info.Verb, verb}, {&info.File, file}, {&info.Parameters, parameters}, {&info.Directory, folder}} {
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
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return 0, ErrDeclined
	}
	return info.Process, err
}
