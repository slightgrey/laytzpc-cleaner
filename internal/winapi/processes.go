package winapi

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// RunningPrograms returns the file names of all running programs in lower case.
func RunningPrograms() (map[string]bool, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	names := map[string]bool{}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		names[strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))] = true
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return names, nil
}
