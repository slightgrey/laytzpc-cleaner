// Package developer finds what developers often leave behind: node_modules
// folders and old backups. It only looks, and only inside folders that the
// user picked.
package developer

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/scanner"
	"laytzpc-cleaner/internal/winapi"
)

// Project is a folder with a package.json and a node_modules folder.
type Project struct {
	Picked       string // the folder that the user chose
	Path         string
	Name         string
	Files        int64
	SizeOnDisk   int64
	LastActivity int64 // latest change outside node_modules, as a Windows file time
	NoLockfile   bool  // reinstalling may give different versions
	SharedStore  bool  // made by pnpm, which shares files between projects
}

// Backup is a large backup or archive file.
type Backup struct {
	Path       string
	Size       int64
	SizeOnDisk int64
	Modified   int64
	Cloud      bool
}

// MinBackup is the smallest backup worth listing.
const MinBackup = 10 << 20

var backupTypes = map[string]bool{".zip": true, ".sql": true, ".gz": true, ".wpress": true, ".bak": true}

var lockfiles = []string{"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb"}

// Result is what a search found.
type Result struct {
	Projects []Project // largest first
	Backups  []Backup  // largest first
	Unread   int       // folders that couldn't be read
}

// Finder searches picked folders.
type Finder struct {
	Guard   *safety.Guard
	Deleter *safety.Deleter
	Folders atomic.Int64 // searched so far
}

// Find searches the picked folders. Folders that aren't allowed are left out.
func (f *Finder) Find(ctx context.Context, picked []string) (*Result, error) {
	r := &Result{}
	for i, folder := range picked {
		inside := func(other string) bool { return safety.Inside(other, folder) }
		if slices.ContainsFunc(picked, inside) || slices.ContainsFunc(picked[:i], func(other string) bool { return safety.Same(other, folder) }) {
			continue // another picked folder already covers it
		}
		real, err := safety.Resolve(folder)
		if err != nil || f.Guard.CheckProject(real) != "" {
			r.Unread++
			continue
		}
		s := search{finder: f, ctx: ctx, result: r, picked: real, buf: make([]byte, winapi.DirBufferSize)}
		s.walk(real, false)
	}
	for i := range r.Projects {
		p := &r.Projects[i]
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		size, err := new(scanner.Scan).Run(ctx, filepath.Join(p.Path, "node_modules"))
		if err != nil {
			r.Unread++
			continue
		}
		p.Files, p.SizeOnDisk = size.TotalFiles(), size.TotalOnDisk()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(r.Projects, func(a, b Project) int {
		return cmp.Or(cmp.Compare(b.SizeOnDisk, a.SizeOnDisk), cmp.Compare(a.Path, b.Path))
	})
	slices.SortFunc(r.Backups, func(a, b Backup) int {
		return cmp.Or(cmp.Compare(b.SizeOnDisk, a.SizeOnDisk), cmp.Compare(a.Path, b.Path))
	})
	return r, nil
}

type search struct {
	finder *Finder
	ctx    context.Context
	result *Result
	picked string
	buf    []byte
}

// walk returns when something in a folder last changed, leaving out
// node_modules. locked says whether a folder above has a lockfile, which is
// where workspaces keep it.
func (s *search) walk(folder string, locked bool) (latest int64) {
	if s.ctx.Err() != nil {
		return 0
	}
	s.finder.Folders.Add(1)
	var folders []string
	var backups []Backup
	var modules, manifest, app, laragon bool
	err := winapi.ReadDir(folder, s.buf, func(e *winapi.DirEntry) bool {
		name := strings.ToLower(e.Name)
		switch {
		case e.IsLink():
		case e.IsDir() && name == "node_modules":
			modules = true
		case e.IsDir():
			folders = append(folders, e.Name)
			app = app || name == "resources"
		default:
			app = app || name == "unins000.exe" || name == "node.exe"
			laragon = laragon || name == "laragon.exe"
			latest = max(latest, e.Modified)
			manifest = manifest || name == "package.json"
			locked = locked || slices.Contains(lockfiles, name)
			if b, ok := s.backup(folder, e); ok {
				backups = append(backups, b)
			}
		}
		return true
	})
	if err != nil {
		s.result.Unread++
		return 0
	}
	if app && safety.InstalledApp(folder) {
		return 0
	}
	s.result.Backups = append(s.result.Backups, backups...)
	for _, name := range folders {
		// Laragon keeps its own programs next to www, where the projects are.
		if safety.NeverProjects(name) || (laragon && !strings.EqualFold(name, "www")) {
			continue
		}
		path := filepath.Join(folder, name)
		if s.finder.Guard.Check(path, false) == "" {
			latest = max(latest, s.walk(path, locked))
		}
	}
	if modules && manifest {
		if _, reason := s.finder.Guard.NodeModules(s.picked, folder); reason == "" && !s.finder.Deleter.Excludes.Covers(filepath.Join(folder, "node_modules")) {
			s.result.Projects = append(s.result.Projects, Project{Picked: s.picked, Path: folder, Name: filepath.Base(folder),
				LastActivity: latest, NoLockfile: !locked, SharedStore: winapi.Exists(filepath.Join(folder, "node_modules", ".pnpm"))})
		}
	}
	return latest
}

func (s *search) backup(folder string, e *winapi.DirEntry) (Backup, bool) {
	if e.SizeOnDisk < MinBackup || e.IsOnlineOnly() || e.Attributes&windows.FILE_ATTRIBUTE_READONLY != 0 ||
		!backupTypes[strings.ToLower(filepath.Ext(e.Name))] {
		return Backup{}, false
	}
	path := filepath.Join(folder, e.Name)
	if s.finder.Deleter.CheckFile(path) != "" {
		return Backup{}, false
	}
	return Backup{Path: path, Size: e.Size, SizeOnDisk: e.SizeOnDisk, Modified: e.Modified, Cloud: e.IsCloud()}, true
}
