package winapi

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procParseDisplayName = shell32.NewProc("SHParseDisplayName")
	procOpenFolderSelect = shell32.NewProc("SHOpenFolderAndSelectItems")
)

// WithCOM runs fn on a thread where Windows shell functions can be used.
func WithCOM(fn func() error) error {
	done := make(chan error, 1)
	go func() {
		// The thread is not unlocked on purpose, so Go discards it afterwards
		// instead of reusing it with COM settings left behind.
		runtime.LockOSThread()
		if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err != nil {
			if errno, ok := err.(windows.Errno); !ok || errno != 1 { // 1 is S_FALSE: already set up
				done <- err
				return
			}
		}
		defer windows.CoUninitialize()
		done <- fn()
	}()
	return <-done
}

// ShowInExplorer opens File Explorer with the file or folder selected. No
// command line is involved, so special characters in the name are safe.
func ShowInExplorer(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return WithCOM(func() error {
		var item unsafe.Pointer
		if hr, _, _ := procParseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&item)), 0, 0); int32(hr) < 0 {
			return fmt.Errorf("find item: %w", windows.Errno(hr))
		}
		defer windows.CoTaskMemFree(item)
		if hr, _, _ := procOpenFolderSelect.Call(uintptr(item), 0, 0, 0); int32(hr) < 0 {
			return fmt.Errorf("open File Explorer: %w", windows.Errno(hr))
		}
		return nil
	})
}
