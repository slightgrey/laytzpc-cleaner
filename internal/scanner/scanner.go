// Package scanner reads folder trees and reports what uses disk space. It never
// changes or opens the files it finds.
package scanner

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// ErrNetworkDrive is returned for network locations, which are not supported.
var ErrNetworkDrive = errors.New("network drives are not supported")

// ErrNotFolder is returned when the chosen path is not a folder.
var ErrNotFolder = errors.New("this is not a folder")

const (
	flagOnlineOnly uint8 = 1 << iota
	flagCloud
	flagRepeatLink // another name for a file that was already counted
	flagGone       // no longer there; see Forget
)

type fileRec struct {
	name     string
	size     int64
	disk     int64
	modified int64
	dir      int32
	flags    uint8
}

type dirRec struct {
	name   string
	disk   int64 // total size on disk, including subfolders
	files  int64 // number of files, including subfolders
	parent int32 // always lower than the folder's own index; -1 for the root
}

// SkippedFolder is a folder that could not be read.
type SkippedFolder struct {
	Path   string
	Reason string
}

// Progress is a snapshot of a running scan.
type Progress struct {
	Files      int64
	SizeOnDisk int64
	Folder     string
}

// Scan is one scan, running or finished.
type Scan struct {
	files   atomic.Int64
	disk    atomic.Int64
	current atomic.Pointer[string]
}

// Progress returns how far the scan has got. It is safe to call at any time.
func (s *Scan) Progress() Progress {
	p := Progress{Files: s.files.Load(), SizeOnDisk: s.disk.Load()}
	if folder := s.current.Load(); folder != nil {
		p.Folder = *folder
	}
	return p
}

// ResolveRoot checks that a chosen folder can be scanned and returns its real path.
func ResolveRoot(path string) (string, error) {
	path = filepath.Clean(path)
	if strings.HasPrefix(winapi.PlainPath(path), `\\`) {
		return "", ErrNetworkDrive
	}
	if !filepath.IsAbs(path) {
		return "", ErrNotFolder
	}
	if winapi.KindOfDrive(filepath.VolumeName(path)+`\`) == winapi.DriveNetwork {
		return "", ErrNetworkDrive
	}
	h, err := winapi.OpenForInfo(path, true)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return "", err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return "", ErrNotFolder
	}
	real, err := winapi.FinalPath(h)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(real, `\\`) {
		return "", ErrNetworkDrive
	}
	return real, nil
}

// Run scans root until it is done or ctx is cancelled. A cancelled scan returns
// what was found so far, marked as incomplete.
func (s *Scan) Run(ctx context.Context, root string) (*Result, error) {
	started := time.Now()
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	st := &state{scan: s, ctx: ctx, seen: newIDSet()}
	st.dirs = []dirRec{{name: root, parent: -1}}
	st.queue.push(job{id: 0, path: root})

	workers := max(4, min(runtime.NumCPU(), 16))
	found := make([][]fileRec, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() { found[i] = st.work() })
	}
	stop := context.AfterFunc(ctx, st.queue.close)
	wg.Wait()
	stop()

	r := &Result{Root: root, Incomplete: ctx.Err() != nil, dirs: st.dirs, Skipped: st.skipped}
	total := 0
	for _, part := range found {
		total += len(part)
	}
	r.files = make([]fileRec, 0, total)
	for i, part := range found {
		r.files = append(r.files, part...)
		found[i] = nil
	}
	r.finish()
	r.Took = time.Since(started)
	return r, nil
}

type job struct {
	path string
	id   int32
}

// queue hands out folders to read. It is empty for good once no folder is
// waiting and no worker is still reading one.
type queue struct {
	mu     sync.Mutex
	cond   sync.Cond
	jobs   []job
	active int
	closed bool
}

func (q *queue) init() {
	if q.cond.L == nil {
		q.cond.L = &q.mu
	}
}

func (q *queue) push(jobs ...job) {
	q.mu.Lock()
	q.init()
	q.jobs = append(q.jobs, jobs...)
	q.mu.Unlock()
	q.cond.Broadcast()
}

func (q *queue) pop() (job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.jobs) == 0 && q.active > 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.jobs) == 0 || q.closed {
		return job{}, false
	}
	j := q.jobs[len(q.jobs)-1]
	q.jobs = q.jobs[:len(q.jobs)-1]
	q.active++
	return j, true
}

func (q *queue) done() {
	q.mu.Lock()
	q.active--
	idle := q.active == 0 && len(q.jobs) == 0
	q.mu.Unlock()
	if idle {
		q.cond.Broadcast()
	}
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}

type state struct {
	scan    *Scan
	ctx     context.Context
	queue   queue
	seen    *idSet
	mu      sync.Mutex // guards dirs and skipped
	dirs    []dirRec
	skipped []SkippedFolder
}

// How many items are read between checks for cancel and progress updates.
const batch = 256

func (st *state) work() []fileRec {
	var files []fileRec
	var names []string
	buf := make([]byte, winapi.DirBufferSize)
	for {
		j, ok := st.queue.pop()
		if !ok {
			return files
		}
		st.scan.current.Store(&j.path)
		names = names[:0]
		var count, disk int64
		report := func() {
			st.scan.files.Add(count)
			st.scan.disk.Add(disk)
			count, disk = 0, 0
		}
		seen := 0
		err := winapi.ReadDir(j.path, buf, func(e *winapi.DirEntry) bool {
			if seen++; seen%batch == 0 {
				report()
				if st.ctx.Err() != nil {
					return false
				}
			}
			if e.IsLink() {
				return true // never followed, and it uses no space of its own
			}
			if e.IsDir() {
				names = append(names, e.Name)
				return true
			}
			f := fileRec{name: e.Name, size: e.Size, disk: e.SizeOnDisk, modified: e.Modified, dir: j.id}
			if e.IsCloud() {
				f.flags |= flagCloud
			}
			if e.IsOnlineOnly() {
				f.flags |= flagOnlineOnly
				f.disk = 0
			}
			if e.HasFileID && f.disk > 0 && !st.seen.add(e.FileID) {
				f.flags |= flagRepeatLink
			} else {
				disk += f.disk
			}
			count++
			files = append(files, f)
			return true
		})
		report()
		st.finishDir(j, names, err)
		st.queue.done()
	}
}

func (st *state) finishDir(j job, names []string, err error) {
	jobs := make([]job, len(names))
	base := j.path
	if !strings.HasSuffix(base, `\`) {
		base += `\`
	}
	st.mu.Lock()
	for i, name := range names {
		jobs[i] = job{id: int32(len(st.dirs)), path: base + name}
		st.dirs = append(st.dirs, dirRec{name: name, parent: j.id})
	}
	if err != nil {
		st.skipped = append(st.skipped, SkippedFolder{Path: j.path, Reason: explain(err)})
	}
	st.mu.Unlock()
	if len(jobs) > 0 {
		st.queue.push(jobs...)
	}
}

// explain turns a Windows error into plain language.
func explain(err error) string {
	switch {
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return "Windows doesn't allow this app to open the folder."
	case errors.Is(err, windows.ERROR_FILE_NOT_FOUND), errors.Is(err, windows.ERROR_PATH_NOT_FOUND):
		return "The folder was moved or deleted during the scan."
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION):
		return "Another program is using the folder."
	case errors.Is(err, windows.ERROR_CRC), errors.Is(err, windows.ERROR_FILE_CORRUPT), errors.Is(err, windows.ERROR_DISK_CORRUPT):
		return "The drive reported an error while reading the folder."
	}
	return "Windows couldn't read the folder: " + err.Error()
}

// idSet remembers which files were counted. It is split up so that workers
// rarely wait for each other.
type idSet struct {
	parts [64]struct {
		mu  sync.Mutex
		ids map[[16]byte]struct{}
	}
}

func newIDSet() *idSet {
	s := &idSet{}
	for i := range s.parts {
		s.parts[i].ids = map[[16]byte]struct{}{}
	}
	return s
}

// add returns false if the file was already there.
func (s *idSet) add(id [16]byte) bool {
	p := &s.parts[(id[0]^id[1])%64]
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.ids[id]; ok {
		return false
	}
	p.ids[id] = struct{}{}
	return true
}
