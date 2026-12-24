// Package safety checks and performs every deletion. No other package may
// delete, replace or recycle files. See section 5 of PRD.md for the rules it
// follows.
package safety

import (
	"errors"
	"path/filepath"
	"strings"

	"laytzpc-cleaner/internal/winapi"
)

var errBadPath = errors.New("the path is empty, relative or not on a local drive")

// Resolve returns the real location of an existing path: links followed, short
// names expanded and ".." removed.
func Resolve(path string) (string, error) {
	if !isLocal(path) {
		return "", errBadPath
	}
	real, err := winapi.RealPath(filepath.Clean(winapi.PlainPath(path)))
	if err != nil {
		return "", err
	}
	if !isLocal(real) {
		return "", errBadPath
	}
	return real, nil
}

// isLocal accepts only full paths that start with a drive letter. A colon
// anywhere else would name a hidden stream inside a file.
func isLocal(path string) bool {
	path = winapi.PlainPath(path)
	if len(path) < 3 || path[1] != ':' || (path[2] != '\\' && path[2] != '/') {
		return false
	}
	letter := path[0] | 0x20
	return letter >= 'a' && letter <= 'z' && !strings.ContainsAny(path[2:], ":\x00")
}

// segments splits a path into parts that can be compared. Windows ignores case,
// and often ignores dots and spaces at the end of a name, so these do too.
func segments(path string) []string {
	parts := strings.FieldsFunc(winapi.PlainPath(path), func(r rune) bool { return r == '\\' || r == '/' })
	for i, part := range parts {
		parts[i] = strings.ToUpper(strings.TrimRight(part, ". "))
	}
	return parts
}

// contains reports whether path is folder itself or somewhere inside it. Whole
// names are compared, so C:\Temp2 is not inside C:\Temp.
func contains(folder, path []string) bool {
	if len(folder) == 0 || len(path) < len(folder) {
		return false
	}
	for i := range folder {
		if folder[i] != path[i] {
			return false
		}
	}
	return true
}

// Inside reports whether path is somewhere inside folder, but not folder itself.
func Inside(folder, path string) bool {
	f, p := segments(folder), segments(path)
	return len(p) > len(f) && contains(f, p)
}

// Same reports whether two paths name the same place.
func Same(a, b string) bool {
	x, y := segments(a), segments(b)
	return len(x) == len(y) && contains(x, y)
}
