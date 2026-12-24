package winapi

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Exists reports whether there is a file or folder at path. Links count as
// existing even if their target is gone.
func Exists(path string) bool {
	name, err := windows.UTF16PtrFromString(ExtendedPath(path))
	if err != nil {
		return false
	}
	_, err = windows.GetFileAttributes(name)
	return err == nil
}

// KnownFolder asks Windows for one of its standard folders, or returns "".
func KnownFolder(id *windows.KNOWNFOLDERID) string {
	path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return ""
	}
	return path
}

// WindowsFolder asks Windows for its own folder. It does not use environment
// variables, which any program can change.
func WindowsFolder() (string, error) { return windows.GetSystemWindowsDirectory() }

// SyncRoots lists the folders that OneDrive and similar apps keep in sync.
func SyncRoots() []string {
	const base = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager`
	var roots []string
	manager, err := registry.OpenKey(registry.LOCAL_MACHINE, base, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer manager.Close()
	providers, _ := manager.ReadSubKeyNames(-1)
	for _, provider := range providers {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, base+`\`+provider+`\UserSyncRoots`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := key.ReadValueNames(-1)
		for _, name := range names {
			if path, _, err := key.GetStringValue(name); err == nil && path != "" {
				roots = append(roots, path)
			}
		}
		key.Close()
	}
	return roots
}
