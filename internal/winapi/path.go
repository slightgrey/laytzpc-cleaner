// Package winapi wraps the Windows calls the app needs.
package winapi

import (
	"strings"

	"golang.org/x/sys/windows"
)

const extendedPrefix = `\\?\`

// ExtendedPath adds the \\?\ prefix, which lets Windows accept paths over 260
// characters. The path must already be absolute and use backslashes, because
// Windows does not clean up prefixed paths.
func ExtendedPath(path string) string {
	switch {
	case strings.HasPrefix(path, extendedPrefix):
		return path
	case strings.HasPrefix(path, `\\`):
		return extendedPrefix + `UNC\` + path[2:]
	default:
		return extendedPrefix + path
	}
}

// PlainPath removes the \\?\ prefix added by ExtendedPath.
func PlainPath(path string) string {
	if rest, ok := strings.CutPrefix(path, extendedPrefix+`UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(path, extendedPrefix)
}

// OpenForInfo opens a file or folder for reading its details only. It never
// reads the contents, so it does not trigger a cloud download. With follow set
// to false, a link is opened itself instead of what it points to.
func OpenForInfo(path string, follow bool) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(ExtendedPath(path))
	if err != nil {
		return windows.InvalidHandle, err
	}
	flags := uint32(windows.FILE_FLAG_BACKUP_SEMANTICS | windows.FILE_FLAG_OPEN_NO_RECALL)
	if !follow {
		flags |= windows.FILE_FLAG_OPEN_REPARSE_POINT
	}
	return windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, flags, 0)
}

// FinalPath returns the real path of an open file or folder, with short names
// expanded and every link on the way resolved.
func FinalPath(h windows.Handle) (string, error) {
	buf := make([]uint16, 512)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return PlainPath(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}

// RealPath follows links and returns the real location of path.
func RealPath(path string) (string, error) {
	h, err := OpenForInfo(path, true)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	return FinalPath(h)
}
