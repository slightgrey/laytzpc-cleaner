package safety

import (
	"strings"

	"laytzpc-cleaner/internal/winapi"
)

// Item records exactly what the preview showed, so that it can be compared
// again just before deleting.
type Item struct {
	Path       string // real path
	Size       int64
	SizeOnDisk int64
	Modified   int64
	FileID     [16]byte
	Folder     bool
	Link       bool // a link itself, never what it points to
}

// NewItem records an entry found in a folder. The folder path must be real.
func NewItem(folder string, e *winapi.DirEntry) Item {
	return Item{Path: strings.TrimSuffix(folder, `\`) + `\` + e.Name, Size: e.Size, SizeOnDisk: e.SizeOnDisk,
		Modified: e.Modified, FileID: e.FileID, Folder: e.IsDir(), Link: e.IsLink()}
}

// Scope is one place that a built-in rule may clean.
type Scope struct {
	Base string // real path of the folder; never deleted itself
	// Match reports whether the rule covers a path, given relative to Base.
	Match func(relative string, folder bool) bool

	// links allows links themselves to be removed. Only NodeModules sets it.
	links bool
}

// Links reports whether links themselves may be removed here.
func (s Scope) Links() bool { return s.links }

// Outcome says what happened to one item.
type Outcome struct {
	Done   bool
	Freed  int64  // space returned to the drive
	Reason string // why it was skipped, in plain language
}

func skipped(reason string) Outcome { return Outcome{Reason: reason} }

// Excludes is the user's list of files and folders that must never be deleted.
type Excludes struct{ folders [][]string }

// NewExcludes prepares the list. Both the path as chosen and its real location
// are excluded.
func NewExcludes(paths []string) *Excludes {
	x := &Excludes{}
	for _, p := range paths {
		x.folders = append(x.folders, segments(p))
		if real, err := Resolve(p); err == nil && !Same(real, p) {
			x.folders = append(x.folders, segments(real))
		}
	}
	return x
}

// Covers reports whether path is excluded, or holds something that is.
func (x *Excludes) Covers(path string) bool {
	if x == nil {
		return false
	}
	p := segments(path)
	for _, folder := range x.folders {
		if contains(folder, p) || contains(p, folder) {
			return true
		}
	}
	return false
}
