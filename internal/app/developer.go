package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/developer"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/settings"
	"laytzpc-cleaner/internal/winapi"
)

// DeveloperService is what the Developer screen can call.
type DeveloperService struct {
	core    *Core
	clean   *CleanService
	recycle *RecycleService

	mu     sync.Mutex
	number int
	found  *developer.Result
}

// NewDeveloperService creates the service.
func NewDeveloperService(core *Core, clean *CleanService, recycle *RecycleService) *DeveloperService {
	return &DeveloperService{core: core, clean: clean, recycle: recycle}
}

// ProjectFolder is a folder that the user picked.
type ProjectFolder struct {
	Path    string `json:"path"`
	Problem string `json:"problem"` // why it can't be searched now, or ""
}

func (s *DeveloperService) folders(v settings.Settings, err error) ([]ProjectFolder, error) {
	switch {
	case errors.Is(err, settings.ErrDamaged):
		return nil, errDamagedSettings
	case err != nil:
		return nil, errors.New("Your settings couldn't be saved. Check that your drive isn't full, then try again.")
	}
	list := []ProjectFolder{}
	for _, path := range v.Projects {
		_, problem := s.checkFolder(path)
		list = append(list, ProjectFolder{Path: path, Problem: problem})
	}
	return list, nil
}

func (s *DeveloperService) checkFolder(path string) (real, problem string) {
	real, err := safety.Resolve(path)
	if err != nil {
		return "", "This folder isn't there now."
	}
	if winapi.KindOfDrive(real[:3]) != winapi.DriveFixed {
		return "", "Only folders on this PC's own drives can be used here."
	}
	return real, s.core.guard.CheckProject(real)
}

// Folders lists the picked project folders.
func (s *DeveloperService) Folders() ([]ProjectFolder, error) {
	if s.core.problem != nil {
		return nil, s.core.problem
	}
	return s.folders(s.core.settings.Load())
}

// Pick asks the user for a project folder.
func (s *DeveloperService) Pick() ([]ProjectFolder, error) {
	if s.core.problem != nil {
		return nil, s.core.problem
	}
	path, err := s.core.host.ChooseFolder("Choose a folder that holds your projects")
	if err != nil {
		return nil, err
	}
	if path == "" {
		return s.Folders()
	}
	real, problem := s.checkFolder(path)
	if problem != "" {
		return nil, errors.New("This folder can't be used. " + problem + " Choose the folder that holds your projects.")
	}
	return s.folders(s.core.settings.Change(func(v *settings.Settings) {
		if !slices.ContainsFunc(v.Projects, func(p string) bool { return strings.EqualFold(p, real) }) {
			v.Projects = append(v.Projects, real)
		}
	}))
}

// Unpick takes a project folder off the list. The folder itself isn't touched.
func (s *DeveloperService) Unpick(path string) ([]ProjectFolder, error) {
	if s.core.problem != nil {
		return nil, s.core.problem
	}
	return s.folders(s.core.settings.Change(func(v *settings.Settings) {
		v.Projects = slices.DeleteFunc(v.Projects, func(p string) bool { return p == path })
	}))
}

// ModuleRow is one node_modules folder.
type ModuleRow struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	Files        int64  `json:"files"`
	Size         int64  `json:"size"`
	LastActivity int64  `json:"lastActivity"` // milliseconds since 1970, or 0
	NoLockfile   bool   `json:"noLockfile"`
	SharedStore  bool   `json:"sharedStore"`
}

// BackupRow is one old backup.
type BackupRow struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

// Finds is what a search of the project folders found.
type Finds struct {
	Number  int         `json:"number"`
	Modules []ModuleRow `json:"modules"`
	Backups []BackupRow `json:"backups"`
	Unread  int         `json:"unread"`
}

func millis(fileTime int64) int64 {
	if fileTime <= 0 {
		return 0
	}
	return winapi.FileTimeToTime(fileTime).UnixMilli()
}

// Find searches the picked folders. It changes nothing.
func (s *DeveloperService) Find() (*Finds, error) {
	d, err := s.core.deleter()
	if err != nil {
		return nil, err
	}
	v, err := s.core.settings.Load()
	if err != nil {
		return nil, errDamagedSettings
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	ctx, end := s.clean.begin()
	defer end()
	finder := &developer.Finder{Guard: s.core.guard, Deleter: d}
	r, err := finder.Find(ctx, v.Projects)
	if err != nil {
		return nil, errStopped
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.number++
	s.found = r
	out := &Finds{Number: s.number, Modules: []ModuleRow{}, Backups: []BackupRow{}, Unread: r.Unread}
	for i, p := range r.Projects {
		out.Modules = append(out.Modules, ModuleRow{ID: i, Name: p.Name, Path: p.Path, Files: p.Files, Size: p.SizeOnDisk,
			LastActivity: millis(p.LastActivity), NoLockfile: p.NoLockfile, SharedStore: p.SharedStore})
	}
	for i, b := range r.Backups {
		out.Backups = append(out.Backups, BackupRow{ID: i, Path: b.Path, Size: b.SizeOnDisk, Modified: millis(b.Modified)})
	}
	return out, nil
}

func (s *DeveloperService) current(number int) (*developer.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found == nil || number != s.number {
		return nil, errOldPreview
	}
	return s.found, nil
}

// PreviewModules lists every file in the chosen node_modules folders. The
// preview is confirmed through CleanService, like any other.
func (s *DeveloperService) PreviewModules(number int, ids []int) (*Preview, error) {
	r, err := s.current(number)
	if err != nil {
		return nil, err
	}
	var modules []cleaner.Module
	for i, id := range ids {
		if id < 0 || id >= len(r.Projects) || slices.Contains(ids[:i], id) {
			return nil, errOldPreview
		}
		p := r.Projects[id]
		modules = append(modules, cleaner.Module{ID: strconv.Itoa(id), Picked: p.Picked, Project: p.Path})
	}
	if len(modules) == 0 {
		return nil, errors.New("Choose at least one folder.")
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	ctx, end := s.clean.begin()
	defer end()
	progress := new(cleaner.Progress)
	stop := s.core.watch(progress)
	p, err := s.core.engine.ScanModules(ctx, modules, progress)
	stop()
	if err != nil {
		return nil, cleanError(err)
	}
	return s.clean.hold(p, &s.clean.modules), nil
}

// PrepareBackups looks at the chosen backups again. They can only be moved to
// the Recycle Bin, through RecycleService.
func (s *DeveloperService) PrepareBackups(number int, ids []int) (*RecyclePlan, error) {
	r, err := s.current(number)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > maxRecycle {
		return nil, errors.New("Choose between 1 and 1,000 files.")
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	d, err := s.core.deleter()
	if err != nil {
		return nil, err
	}
	plan := s.recycle.plan(logBackups, 0)
	for i, id := range ids {
		if id < 0 || id >= len(r.Backups) || slices.Contains(ids[:i], id) {
			return nil, errOldPreview
		}
		b := r.Backups[id]
		item, reason := d.Look(b.Path)
		if reason == "" && (item.Size != b.Size || item.Modified != b.Modified) {
			reason = "It changed since the search. Search again to see the current file."
		}
		plan.add(0, item, RecycleFile{Path: b.Path, Size: b.SizeOnDisk, Blocked: reason, Synced: b.Cloud})
	}
	return plan.RecyclePlan, nil
}

// Tool is one cache that an outside tool cleans.
type Tool struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	About   string `json:"about"`
	Command string `json:"command"` // exactly what runs
	Program string `json:"program"` // the full path of the tool
	Size    int64  `json:"size"`    // an estimate
	Problem string `json:"problem"` // why it can't be used now, or ""
}

// DockerUsage is how much space one kind of Docker data takes.
type DockerUsage struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// ToolList is every outside tool, with what Docker uses in all.
type ToolList struct {
	Tools  []Tool        `json:"tools"`
	Docker []DockerUsage `json:"docker"` // empty if Docker isn't running
}

// Tools looks at the caches of npm, Composer and Docker. It changes nothing.
func (s *DeveloperService) Tools() (*ToolList, error) {
	d, err := s.core.deleter()
	if err != nil {
		return nil, err
	}
	list := make([]Tool, len(developer.Caches))
	var all sync.WaitGroup
	for i, c := range developer.Caches {
		all.Go(func() {
			state := c.Look(context.Background(), s.core.tools, d)
			list[i] = Tool{ID: string(c.ID), Name: c.Name, About: c.About, Command: state.Command, Program: state.Program,
				Size: state.Size, Problem: state.Problem}
		})
	}
	docker := []DockerUsage{}
	for _, u := range developer.DockerUsage(context.Background(), s.core.tools) {
		docker = append(docker, DockerUsage(u))
	}
	all.Wait()
	return &ToolList{Tools: list, Docker: docker}, nil
}

// ToolResult is what an outside tool did.
type ToolResult struct {
	Freed   int64  `json:"freed"`
	Problem string `json:"problem"`
}

// RunTool runs one command from the fixed list. Calling it is the user's
// confirmation; the UI shows the exact command first.
func (s *DeveloperService) RunTool(id string) (*ToolResult, error) {
	i := slices.IndexFunc(developer.Caches, func(c developer.Cache) bool { return string(c.ID) == id })
	if i < 0 {
		return nil, errors.New("This app can't run that command.")
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	d, err := s.core.deleter()
	if err != nil {
		return nil, err
	}
	log, err := s.core.log.Start()
	if err != nil {
		return nil, errors.New("The log couldn't be written, so nothing was cleaned. Check that your drive isn't full, then try again.")
	}
	ctx, end := s.clean.begin()
	defer end()
	freed, problem := developer.Caches[i].Clean(ctx, s.core.tools, d, log)
	if err := log.Close(ctx.Err() != nil); err != nil && problem == "" {
		problem = "The end of this action couldn't be written to the log."
	}
	return &ToolResult{Freed: freed, Problem: problem}, nil
}
