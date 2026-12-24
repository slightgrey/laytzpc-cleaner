package scanner

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"

	"laytzpc-cleaner/internal/winapi"
)

// Result holds a finished scan. It keeps names and parent folders rather than
// full paths, so large scans stay small in memory.
type Result struct {
	Root       string
	Incomplete bool
	Skipped    []SkippedFolder
	Took       time.Duration

	files []fileRec
	dirs  []dirRec
	// The subfolders of folder i are kids[kidsAt[i]:kidsAt[i+1]], largest first.
	kids   []int32
	kidsAt []int32

	mu        sync.Mutex
	lastQuery Query
	lastIDs   []int32
	lastSize  int64
	hasLast   bool
}

// finish adds up folder totals and links folders to their subfolders.
func (r *Result) finish() {
	for i := range r.files {
		f := &r.files[i]
		d := &r.dirs[f.dir]
		d.files++
		if f.flags&flagRepeatLink == 0 {
			d.disk += f.disk
		}
	}
	// A parent always has a lower index than its subfolders, so going backwards
	// means every folder is complete before it is added to its parent.
	r.kidsAt = make([]int32, len(r.dirs)+1)
	for i := len(r.dirs) - 1; i > 0; i-- {
		d := r.dirs[i]
		r.dirs[d.parent].disk += d.disk
		r.dirs[d.parent].files += d.files
		r.kidsAt[d.parent+1]++
	}
	for i := 1; i < len(r.kidsAt); i++ {
		r.kidsAt[i] += r.kidsAt[i-1]
	}
	r.kids = make([]int32, max(len(r.dirs)-1, 0))
	next := slices.Clone(r.kidsAt)
	for i := 1; i < len(r.dirs); i++ {
		p := r.dirs[i].parent
		r.kids[next[p]] = int32(i)
		next[p]++
	}
	for i := range r.dirs {
		r.sortKids(int32(i))
	}
}

// TotalFiles returns how many files were found.
func (r *Result) TotalFiles() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dirs[0].files
}

// TotalFolders returns how many folders were found, including the root.
func (r *Result) TotalFolders() int64 { return int64(len(r.dirs)) }

// TotalOnDisk returns the space used by everything that was found.
func (r *Result) TotalOnDisk() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dirs[0].disk
}

// Forget takes a file that is no longer there out of the results.
func (r *Result) Forget(id int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id < 0 || int(id) >= len(r.files) || r.files[id].flags&flagGone != 0 {
		return
	}
	f := &r.files[id]
	f.flags |= flagGone
	r.hasLast = false
	for dir := f.dir; ; dir = r.dirs[dir].parent {
		r.dirs[dir].files--
		if f.flags&flagRepeatLink == 0 {
			r.dirs[dir].disk -= f.disk
		}
		r.sortKids(dir)
		if dir == 0 {
			return
		}
	}
}

func (r *Result) sortKids(dir int32) {
	slices.SortFunc(r.kids[r.kidsAt[dir]:r.kidsAt[dir+1]], func(a, b int32) int {
		return cmp.Or(cmp.Compare(r.dirs[b].disk, r.dirs[a].disk), compareNames(r.dirs[a].name, r.dirs[b].name))
	})
}

// DirPath returns the full path of a folder.
func (r *Result) DirPath(id int32) (string, bool) {
	if id < 0 || int(id) >= len(r.dirs) {
		return "", false
	}
	var names []string
	for id != 0 {
		names = append(names, r.dirs[id].name)
		id = r.dirs[id].parent
	}
	slices.Reverse(names)
	root := r.dirs[0].name
	if len(names) == 0 {
		return root, true
	}
	return strings.TrimSuffix(root, `\`) + `\` + strings.Join(names, `\`), true
}

// FilePath returns the full path of a file.
func (r *Result) FilePath(id int32) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id < 0 || int(id) >= len(r.files) || r.files[id].flags&flagGone != 0 {
		return "", false
	}
	f := &r.files[id]
	dir, _ := r.DirPath(f.dir)
	return strings.TrimSuffix(dir, `\`) + `\` + f.name, true
}

// SortKey is a column files can be sorted by.
type SortKey string

const (
	SortSize     SortKey = "size"
	SortName     SortKey = "name"
	SortPath     SortKey = "path"
	SortKind     SortKey = "kind"
	SortModified SortKey = "modified"
)

// Query selects and sorts files. The zero value returns every file, largest first.
type Query struct {
	MinSize       int64 // size on disk, or file length for online-only files
	Kind          Kind
	OlderThanDays int
	Search        string
	Sort          SortKey
	Ascending     bool
}

// ByID returns one file.
func (r *Result) ByID(id int32) (File, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id < 0 || int(id) >= len(r.files) || r.files[id].flags&flagGone != 0 {
		return File{}, false
	}
	return r.file(id), true
}

// File is one row of a file list.
type File struct {
	ID         int32
	Name       string
	Folder     string
	Kind       Kind
	Size       int64
	SizeOnDisk int64
	Modified   time.Time
	OnlineOnly bool
	Cloud      bool
	RepeatLink bool
}

// Files returns one page of the files that match q, with the number and size of
// all matches. The last query is remembered, so scrolling doesn't sort again.
func (r *Result) Files(q Query, offset, limit int) (page []File, total int, size int64) {
	r.mu.Lock()
	if !r.hasLast || r.lastQuery != q {
		r.lastIDs, r.lastSize = r.find(q, time.Now())
		r.lastQuery, r.hasLast = q, true
	}
	ids, size := r.lastIDs, r.lastSize
	defer r.mu.Unlock()

	start := min(max(offset, 0), len(ids))
	end := min(start+max(limit, 0), len(ids))
	page = make([]File, 0, end-start)
	for _, id := range ids[start:end] {
		page = append(page, r.file(id))
	}
	return page, len(ids), size
}

func (r *Result) file(id int32) File {
	f := &r.files[id]
	dir, _ := r.DirPath(f.dir)
	return File{
		ID: id, Name: f.name, Folder: dir, Kind: KindOf(f.name),
		Size: f.size, SizeOnDisk: f.disk, Modified: winapi.FileTimeToTime(f.modified),
		OnlineOnly: f.flags&flagOnlineOnly != 0,
		Cloud:      f.flags&flagCloud != 0,
		RepeatLink: f.flags&flagRepeatLink != 0,
	}
}

func (f *fileRec) sortSize() int64 {
	if f.flags&flagOnlineOnly != 0 {
		return f.size
	}
	return f.disk
}

func (r *Result) find(q Query, now time.Time) ([]int32, int64) {
	search := strings.ToLower(strings.TrimSpace(q.Search))
	cutoff := now.AddDate(0, 0, -q.OlderThanDays)
	var ids []int32
	var size int64
	for i := range r.files {
		f := &r.files[i]
		if f.flags&flagGone != 0 || f.sortSize() < q.MinSize {
			continue
		}
		if q.Kind != "" && KindOf(f.name) != q.Kind {
			continue
		}
		if q.OlderThanDays > 0 && !winapi.FileTimeToTime(f.modified).Before(cutoff) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(f.name), search) {
			continue
		}
		ids = append(ids, int32(i))
		if f.flags&flagRepeatLink == 0 {
			size += f.disk
		}
	}
	r.sort(ids, q)
	return ids, size
}

func (r *Result) sort(ids []int32, q Query) {
	var paths []string
	if q.Sort == SortPath {
		paths = make([]string, len(r.dirs))
		for i := range r.dirs {
			paths[i], _ = r.DirPath(int32(i))
		}
	}
	slices.SortFunc(ids, func(x, y int32) int {
		a, b := &r.files[x], &r.files[y]
		var c int
		switch q.Sort {
		case SortName:
			c = compareNames(a.name, b.name)
		case SortPath:
			c = compareNames(paths[a.dir], paths[b.dir])
		case SortKind:
			c = cmp.Compare(KindOf(a.name), KindOf(b.name))
		case SortModified:
			c = cmp.Compare(a.modified, b.modified)
		default:
			c = cmp.Compare(a.sortSize(), b.sortSize())
		}
		if !q.Ascending {
			c = -c
		}
		// Ties always end up in the same order, so pages never overlap.
		return cmp.Or(c, compareNames(a.name, b.name), cmp.Compare(x, y))
	})
}

func compareNames(a, b string) int {
	for a != "" && b != "" {
		x, y := lower(a[0]), lower(b[0])
		if x != y {
			return cmp.Compare(x, y)
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// Folder is one row of the folder tree.
type Folder struct {
	ID         int32
	Name       string
	SizeOnDisk int64
	Files      int64
	Subfolders int
}

// Folder returns one folder. The root has ID 0.
func (r *Result) Folder(id int32) (Folder, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.folder(id)
}

func (r *Result) folder(id int32) (Folder, bool) {
	if id < 0 || int(id) >= len(r.dirs) {
		return Folder{}, false
	}
	d := &r.dirs[id]
	return Folder{ID: id, Name: d.name, SizeOnDisk: d.disk, Files: d.files,
		Subfolders: int(r.kidsAt[id+1] - r.kidsAt[id])}, true
}

// Subfolders returns one page of a folder's subfolders, largest first.
func (r *Result) Subfolders(id int32, offset, limit int) (page []Folder, total int) {
	if id < 0 || int(id) >= len(r.dirs) {
		return nil, 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	kids := r.kids[r.kidsAt[id]:r.kidsAt[id+1]]
	start := min(max(offset, 0), len(kids))
	end := min(start+max(limit, 0), len(kids))
	page = make([]Folder, 0, end-start)
	for _, kid := range kids[start:end] {
		f, _ := r.folder(kid)
		page = append(page, f)
	}
	return page, len(kids)
}
