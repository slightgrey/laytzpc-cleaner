package cleaner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/rules"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/winapi"
)

// Preparation is extra work that a category needs before and after cleaning.
type Preparation interface {
	// Ready returns why the category can't be cleaned now, or "".
	Ready() string
	// Begin returns either a reason not to clean, or a function that must be
	// called afterwards. That function returns a problem to report, or "".
	Begin(context.Context) (end func() string, reason string)
}

// Engine finds and cleans files for a set of rules.
type Engine struct {
	Rules    []rules.Rule
	Guard    *safety.Guard
	Excludes func() ([]string, error) // read again for every scan and cleanup
	Getenv   func(string) string
	Running  func() (map[string]bool, error)
	Bin      safety.Bin      // nil if this engine doesn't handle the Recycle Bin
	Drives   func() []string // drives whose Recycle Bin is offered
	Log      logger.Journal
	// Windows says where the Windows folder is.
	Windows func() (string, error)
	// Prepare holds extra work for some categories, such as stopping services.
	Prepare map[string]Preparation
}

// Categories lists what this engine can clean.
func (e *Engine) Categories() []Category { return categories(e.Rules, e.Bin != nil) }

// Progress counts what a scan or cleanup has handled so far.
type Progress struct {
	Items atomic.Int64
	Bytes atomic.Int64
}

type entry struct {
	item  safety.Item
	scope int
}

type scope struct {
	safety.Scope
	rule *rules.Rule
}

// Found is what a scan found for one category.
type Found struct {
	Category Category
	Log      string // the category's name in the log, if it isn't its ID
	Files    int64
	Size     int64
	Notes    []string // things the user should know, such as a running browser
	Bins     []safety.BinContents
	Here     bool // there is a place for this on the drive that was asked for

	scopes  []scope
	entries []entry // a folder always comes after everything inside it
	files   []int32 // positions of the files in entries
}

// FileInfo is one line of the file list in a preview.
type FileInfo struct {
	Path string
	Size int64
}

// Listed returns how many files List can return.
func (f *Found) Listed() int { return len(f.files) }

// List returns one page of the files in a preview.
func (f *Found) List(offset, limit int) []FileInfo {
	start := min(max(offset, 0), len(f.files))
	end := min(start+max(limit, 0), len(f.files))
	page := make([]FileInfo, 0, end-start)
	for _, i := range f.files[start:end] {
		item := f.entries[i].item
		page = append(page, FileInfo{Path: item.Path, Size: item.SizeOnDisk})
	}
	return page
}

// Preview is the exact list of what would be cleaned. Nothing else can be.
type Preview struct {
	Found     []*Found
	engine    *Engine
	confirmed atomic.Bool
}

// Get returns the part of the preview for one category.
func (p *Preview) Get(category string) (*Found, bool) {
	i := slices.IndexFunc(p.Found, func(f *Found) bool { return f.Category.ID == category })
	if i < 0 {
		return nil, false
	}
	return p.Found[i], true
}

// ErrUnknownCategory is returned for a category this engine doesn't have.
var ErrUnknownCategory = errors.New("unknown category")

func (e *Engine) deleter() (*safety.Deleter, error) {
	paths, err := e.Excludes()
	if err != nil {
		return nil, err
	}
	e.Guard.ForgetFolders()
	return &safety.Deleter{Guard: e.Guard, Excludes: safety.NewExcludes(paths)}, nil
}

// Scan finds what could be cleaned on every drive. It changes nothing.
func (e *Engine) Scan(ctx context.Context, ids []string, progress *Progress) (*Preview, error) {
	return e.ScanDrive(ctx, ids, "", progress)
}

// ScanDrive is like Scan, but only for one drive, such as `C:\`. An empty drive
// means all of them.
func (e *Engine) ScanDrive(ctx context.Context, ids []string, drive string, progress *Progress) (*Preview, error) {
	d, err := e.deleter()
	if err != nil {
		return nil, err
	}
	known := e.Categories()
	p := &Preview{engine: e}
	for _, id := range ids {
		i := slices.IndexFunc(known, func(c Category) bool { return c.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("%w: %q", ErrUnknownCategory, id)
		}
		f := &Found{Category: known[i]}
		if id == RecycleBin {
			e.scanBins(f, drive)
		} else {
			e.scanRules(ctx, f, d, drive, progress)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p.Found = append(p.Found, f)
	}
	return p, nil
}

// isOn reports whether a path is on a drive. An empty drive means any.
func isOn(path, drive string) bool { return drive == "" || strings.EqualFold(path[:3], drive) }

func (e *Engine) scanBins(f *Found, only string) {
	for _, drive := range e.Drives() {
		if !isOn(drive, only) {
			continue
		}
		f.Here = true
		c, err := e.Bin.Contents(drive)
		if err != nil {
			f.Notes = append(f.Notes, fmt.Sprintf("The Recycle Bin on %s couldn't be read.", drive))
			continue
		}
		if c.Items > 0 {
			f.Bins = append(f.Bins, c)
			f.Files += c.Items
			f.Size += c.Size
		}
	}
}

func (e *Engine) scanRules(ctx context.Context, f *Found, d *safety.Deleter, drive string, progress *Progress) {
	now := time.Now()
	if p := e.Prepare[f.Category.ID]; p != nil {
		if reason := p.Ready(); reason != "" {
			f.Notes = append(f.Notes, reason)
			_ = e.Log.Note(f.Category.ID, reason)
			return
		}
	}
	for _, rule := range rulesOf(e.Rules, f.Category.ID) {
		if note := e.runningNote(&rule); note != "" {
			if e.anyOn(&rule, drive) {
				f.Here = true
				f.Notes = append(f.Notes, note)
			}
			continue
		}
		for _, loc := range rule.Locations {
			base, note := e.base(loc)
			if note != "" {
				f.Notes = append(f.Notes, note)
				_ = e.Log.Note(rule.Category, note) // a scan changes nothing, so it can go on
			}
			if base == "" || !isOn(base, drive) {
				continue
			}
			f.Here = true
			f.scopes = append(f.scopes, scope{safety.Scope{Base: base, Match: loc.Match}, &rule})
			w := walker{ctx: ctx, found: f, deleter: d, scope: len(f.scopes) - 1, mayContain: loc.MayContain, now: now,
				progress: progress, buf: make([]byte, winapi.DirBufferSize), seen: map[[16]byte]bool{}}
			w.walk(base, "")
		}
	}
}

// anyOn reports whether a rule has a location on the drive.
func (e *Engine) anyOn(rule *rules.Rule, drive string) bool {
	return slices.ContainsFunc(rule.Locations, func(loc rules.Location) bool {
		base, _ := e.base(loc)
		return base != "" && isOn(base, drive)
	})
}

// base finds a location on this PC. An empty base means there is nothing to
// clean, or that it isn't clear enough to clean safely.
func (e *Engine) base(loc rules.Location) (base, note string) {
	path, err := loc.Expand(e.Getenv, e.Windows)
	if err != nil {
		return "", "A folder was left out because Windows didn't say clearly where it is."
	}
	base, err = safety.Resolve(path)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return "", ""
	}
	if err != nil {
		return "", "A folder was left out because Windows couldn't open it: " + path
	}
	if loc.IsSystem() && !safety.Same(base, path) {
		return "", "A Windows folder was left out because it is a link to another place: " + path
	}
	if loc.IsTemp() {
		if reason := e.Guard.CheckTemp(base); reason != "" {
			return "", reason
		}
		if reason := e.Guard.Check(base, true); reason != "" {
			return "", "The temp folder was left out. " + reason
		}
	}
	return base, ""
}

var programNames = map[string]string{"chrome.exe": "Google Chrome", "msedge.exe": "Microsoft Edge", "firefox.exe": "Mozilla Firefox"}

// runningNote returns a note if a program that uses the rule's files is open.
func (e *Engine) runningNote(rule *rules.Rule) string {
	if len(rule.SkipIfRunning) == 0 {
		return ""
	}
	running, err := e.Running()
	for _, program := range rule.SkipIfRunning {
		if err == nil && !running[strings.ToLower(program)] {
			continue
		}
		name := programNames[strings.ToLower(program)]
		if name == "" {
			name = program
		}
		if err != nil {
			return "Windows couldn't say whether " + name + " is open, so it was skipped."
		}
		note := name + " is open, so it was skipped. Close it and check again."
		if program == "msedge.exe" {
			note = name + " is running, so it was skipped. Edge often keeps running after you close its window. To stop it, turn off \"Startup boost\" and \"Continue running background extensions\" in Edge's settings, close Edge and check again."
		}
		return note
	}
	return ""
}

type walker struct {
	ctx        context.Context
	found      *Found
	deleter    *safety.Deleter
	mayContain func(relative string) bool
	scope      int
	now        time.Time
	progress   *Progress
	buf        []byte
	seen       map[[16]byte]bool
}

// walk lists a folder and returns whether everything in it was included, which
// means that the folder itself could go too.
func (w *walker) walk(folder, relative string) bool {
	if w.ctx.Err() != nil {
		return false
	}
	scope := &w.found.scopes[w.scope]
	all := true
	var folders []safety.Item
	var old []bool
	err := winapi.ReadDir(folder, w.buf, func(e *winapi.DirEntry) bool {
		item := safety.NewItem(folder, e)
		name := join(relative, e.Name)
		if e.IsDir() && !e.IsLink() {
			if w.mayContain(name) {
				folders = append(folders, item)
				old = append(old, scope.rule.OldEnough(e, w.now))
			} else {
				all = false
			}
			return true
		}
		if (e.IsLink() && !scope.Links()) || e.IsOnlineOnly() || (!e.IsDir() && e.Attributes&windows.FILE_ATTRIBUTE_READONLY != 0) ||
			!scope.rule.OldEnough(e, w.now) || w.deleter.Allowed(item, scope.Scope) != "" {
			all = false
			return true
		}
		w.add(item)
		return w.ctx.Err() == nil
	})
	if err != nil {
		all = false
	}
	for i, item := range folders {
		empty := w.walk(item.Path, join(relative, item.Path[strings.LastIndexByte(item.Path, '\\')+1:]))
		if empty && old[i] && w.deleter.Allowed(item, scope.Scope) == "" {
			w.found.entries = append(w.found.entries, entry{item, w.scope})
		} else {
			all = false
		}
	}
	return all
}

func (w *walker) add(item safety.Item) {
	f := w.found
	f.files = append(f.files, int32(len(f.entries)))
	f.entries = append(f.entries, entry{item, w.scope})
	f.Files++
	w.progress.Items.Add(1)
	if !w.seen[item.FileID] { // count hard-linked files once
		w.seen[item.FileID] = true
		f.Size += item.SizeOnDisk
		w.progress.Bytes.Add(item.SizeOnDisk)
	}
}

func join(folder, name string) string {
	if folder == "" {
		return name
	}
	return folder + `\` + name
}

// Confirmed is a preview that the user agreed to. It can be used once.
type Confirmed struct {
	preview *Preview
	ids     []string
	used    atomic.Bool
}

var (
	// ErrAlreadyUsed is returned when a preview is confirmed or cleaned twice.
	ErrAlreadyUsed = errors.New("this preview was already used")
	// ErrNotConfirmed is returned when there is no confirmed preview to clean.
	ErrNotConfirmed = errors.New("nothing was confirmed")
)

// Confirm records that the user agreed to clean these categories.
func (p *Preview) Confirm(ids []string) (*Confirmed, error) {
	if len(ids) == 0 {
		return nil, ErrNotConfirmed
	}
	for i, id := range ids {
		if _, ok := p.Get(id); !ok || slices.Contains(ids[:i], id) {
			return nil, fmt.Errorf("%w: %q", ErrUnknownCategory, id)
		}
	}
	if !p.confirmed.CompareAndSwap(false, true) {
		return nil, ErrAlreadyUsed
	}
	return &Confirmed{preview: p, ids: slices.Clone(ids)}, nil
}

// Skipped is an item that was left in place.
type Skipped struct {
	Path   string
	Reason string
}

// Report is what a cleanup did in one category.
type Report struct {
	Category Category
	Removed  int64
	Freed    int64
	Skipped  []Skipped
}

// Results is what a whole cleanup did.
type Results struct {
	Reports   []*Report
	Cancelled bool
	Problem   string // set if the cleanup had to stop early
}

// Freed returns the space that was returned to the drives.
func (r *Results) Freed() (total int64) {
	for _, c := range r.Reports {
		total += c.Freed
	}
	return total
}

// Clean removes what a confirmed preview listed, and nothing else.
func (e *Engine) Clean(ctx context.Context, c *Confirmed, progress *Progress) (*Results, error) {
	if c == nil || c.preview == nil || c.preview.engine != e {
		return nil, ErrNotConfirmed
	}
	if !c.used.CompareAndSwap(false, true) {
		return nil, ErrAlreadyUsed
	}
	d, err := e.deleter()
	if err != nil {
		return nil, err
	}
	log, err := e.Log.Start()
	if err != nil {
		return nil, fmt.Errorf("the log couldn't be written: %w", err)
	}
	r := &Results{}
	var problems []string
	for _, id := range c.ids {
		f, _ := c.preview.Get(id)
		report := &Report{Category: f.Category}
		r.Reports = append(r.Reports, report)
		run := run{engine: e, ctx: ctx, deleter: d, log: log, found: f, report: report, progress: progress}
		var problem string
		if problem, err = run.prepared(); problem != "" {
			problems = append(problems, problem)
		}
		if err != nil {
			break
		}
	}
	r.Cancelled = ctx.Err() != nil
	if err != nil && !r.Cancelled {
		problems = append(problems, "The cleanup stopped because its log couldn't be written. Check that your drive isn't full, then check again.")
	}
	if closeErr := log.Close(r.Cancelled); closeErr != nil && err == nil {
		problems = append(problems, "The end of the cleanup couldn't be written to the log.")
	}
	r.Problem = strings.Join(problems, " ")
	return r, nil
}

type run struct {
	engine   *Engine
	ctx      context.Context
	deleter  *safety.Deleter
	log      logger.Record
	found    *Found
	report   *Report
	progress *Progress
}

// prepared cleans one category, with the extra work it needs around it.
func (r *run) prepared() (problem string, err error) {
	p := r.engine.Prepare[r.found.Category.ID]
	if p == nil || len(r.found.entries) == 0 {
		return "", r.all("")
	}
	reason := p.Ready()
	if reason == "" {
		var end func() string
		if end, reason = p.Begin(r.ctx); end != nil {
			defer func() { problem = end() }()
		}
	}
	return "", r.all(reason)
}

// all removes everything the preview listed. If there is a reason not to, it
// only records that.
func (r *run) all(reason string) error {
	for _, shown := range r.found.Bins {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if err := r.record(shown.Drive+"$Recycle.Bin", shown.Size, shown.Items, logger.Emptied, safety.EmptyBin(r.engine.Bin, shown)); err != nil {
			return err
		}
	}
	// A browser may have been opened since the preview.
	notes := make([]string, len(r.found.scopes))
	for i, s := range r.found.scopes {
		if notes[i] = reason; reason == "" {
			notes[i] = r.engine.runningNote(s.rule)
		}
	}
	for _, entry := range r.found.entries {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		var out safety.Outcome
		if note := notes[entry.scope]; note != "" {
			out.Reason = note
		} else {
			out = r.deleter.Delete(entry.item, r.found.scopes[entry.scope].Scope)
		}
		count := int64(1)
		if entry.item.Folder && !entry.item.Link {
			count = 0
		}
		if err := r.record(entry.item.Path, entry.item.SizeOnDisk, count, logger.Deleted, out); err != nil {
			return err
		}
	}
	return nil
}

func (r *run) record(path string, size, count int64, done logger.Result, out safety.Outcome) error {
	line := logger.Entry{Category: cmp.Or(r.found.Log, r.found.Category.ID), Path: path, Size: size, Items: count, Result: done, Reason: out.Reason}
	r.progress.Items.Add(count)
	if out.Done {
		r.report.Removed += count
		r.report.Freed += out.Freed
		r.progress.Bytes.Add(out.Freed)
		line.Freed = out.Freed
	} else {
		line.Result = logger.Skipped
		// A folder that kept a skipped file is not news of its own.
		if count > 0 || out.Reason != safety.SkipNotEmpty {
			r.report.Skipped = append(r.report.Skipped, Skipped{Path: path, Reason: out.Reason})
		}
	}
	return r.log.Write(line)
}
