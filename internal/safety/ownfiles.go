package safety

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

var logName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.jsonl$`)

// LogName returns the name of the log file for a day.
func LogName(day time.Time) string { return day.Format(time.DateOnly) + ".jsonl" }

// DeleteOldLogs removes this app's own logs from before a day. Only files in
// the log folder with exactly the right kind of name are touched.
func DeleteOldLogs(folder string, before time.Time) error {
	folder, err := Resolve(folder)
	if err != nil {
		return err
	}
	var old []Item
	err = winapi.ReadDir(folder, make([]byte, winapi.DirBufferSize), func(e *winapi.DirEntry) bool {
		if !e.IsDir() && !e.IsLink() && isOldLog(e.Name, before) {
			old = append(old, NewItem(folder, e))
		}
		return true
	})
	if err != nil {
		return err
	}
	// The guard protects the app's own files, so this uses one without any.
	d := Deleter{Guard: NewGuard(Locations{})}
	scope := Scope{Base: folder, Match: func(name string, isFolder bool) bool { return !isFolder && isOldLog(name, before) }}
	for _, item := range old {
		d.Delete(item, scope)
	}
	return nil
}

func isOldLog(name string, before time.Time) bool {
	return logName.MatchString(name) && name < LogName(before)
}

// ReplaceOwnFile saves one of the app's own files so that a crash leaves either
// the old or the new version, never half of one.
func ReplaceOwnFile(folder, name string, data []byte) error {
	if name == "" || filepath.Base(name) != name || !isLocal(folder) {
		return errors.New("not one of the app's own files")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	path := filepath.Join(folder, name)
	next := path + ".new"
	f, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(winapi.ExtendedPath(next))
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(winapi.ExtendedPath(path))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
