package safety

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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

// DownloadFolder is where the app keeps an update that it is about to install.
const DownloadFolder = "Update"

// Everything the app keeps in its data folder.
var ownData = []string{"settings.json", "settings.json.new", "logs", "WebView2", DownloadFolder}

// DeleteDownload removes an update that was downloaded earlier.
func DeleteDownload(folder string) { _, _ = deleteOwn(folder, []string{DownloadFolder}) }

// DeleteOwnData removes the app's settings, logs and browser files, and then
// its data folder. Anything else in that folder stays. It returns how many
// files and folders couldn't be removed.
func DeleteOwnData(folder string) (left int, err error) {
	left, err = deleteOwn(folder, ownData)
	if err != nil || left > 0 || !winapi.Exists(folder) {
		return left, err
	}
	folder, err = Resolve(folder)
	if err != nil {
		return 0, err
	}
	parent, name := filepath.Dir(folder), filepath.Base(folder)
	err = winapi.ReadDir(parent, make([]byte, winapi.DirBufferSize), func(e *winapi.DirEntry) bool {
		if e.Name != name {
			return true
		}
		d := Deleter{Guard: NewGuard(Locations{})}
		d.Delete(NewItem(parent, e), Scope{Base: parent, Match: func(relative string, isFolder bool) bool { return isFolder && relative == name }})
		return false
	})
	return 0, err
}

func deleteOwn(folder string, names []string) (left int, err error) {
	if !winapi.Exists(folder) {
		return 0, nil
	}
	parent, err := Resolve(filepath.Dir(folder))
	if err != nil {
		return 0, err
	}
	real, err := Resolve(folder)
	if err != nil {
		return 0, err
	}
	if !Same(real, filepath.Join(parent, filepath.Base(folder))) {
		return 0, errors.New("the app's data folder is a link to another place")
	}
	d := Deleter{Guard: NewGuard(Locations{})}
	// Links are removed themselves. What they point to is never touched.
	scope := Scope{Base: real, links: true, Match: func(relative string, _ bool) bool {
		top := segments(relative)
		return len(top) > 0 && slices.ContainsFunc(names, func(name string) bool { return top[0] == strings.ToUpper(name) })
	}}
	var clear func(dir string) error
	clear = func(dir string) error {
		var items []Item
		if err := winapi.ReadDir(dir, make([]byte, winapi.DirBufferSize), func(e *winapi.DirEntry) bool {
			if item := NewItem(dir, e); scope.Match(relative(item.Path, len(segments(real))), item.Folder) {
				items = append(items, item)
			}
			return true
		}); err != nil {
			return err
		}
		for _, item := range items {
			if item.Folder && !item.Link {
				if err := clear(item.Path); err != nil {
					left++
					continue
				}
			}
			if o := d.Delete(item, scope); !o.Done && o.Reason != SkipGone {
				left++
			}
		}
		return nil
	}
	err = clear(real)
	return left, err
}
