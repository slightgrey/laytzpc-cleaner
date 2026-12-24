package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/settings"
)

// CleanService is what the UI can call to clean up. The UI refers to a preview
// by number and never sends a path.
type CleanService struct {
	core *Core

	mu       sync.Mutex
	number   int                      // the newest preview, from here or from the helper
	previews map[int]*cleaner.Preview // those that can still be used, by number
	user     int                      // the latest preview of Clean Up
	modules  int                      // the latest preview of node_modules folders
	admin    admin
	skipped  map[int]map[string][]cleaner.Skipped // by preview and category
	cancel   context.CancelFunc
}

// NewCleanService creates the service.
func NewCleanService(core *Core) *CleanService {
	return &CleanService{core: core, previews: map[int]*cleaner.Preview{}, skipped: map[int]map[string][]cleaner.Skipped{}}
}

// Category is one card on the Clean Up screen.
type Category struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Safe           bool   `json:"safe"` // otherwise "Review first"
	DefaultEnabled bool   `json:"defaultEnabled"`
	Admin          bool   `json:"admin"`
}

func category(c cleaner.Category) Category {
	return Category{ID: c.ID, Name: c.Name, Description: c.Description, Safe: c.Risk == "safe",
		DefaultEnabled: c.DefaultEnabled, Admin: c.RequiresAdmin}
}

// Categories lists what can be cleaned.
func (s *CleanService) Categories() ([]Category, error) {
	if s.core.problem != nil {
		return nil, s.core.problem
	}
	list := []Category{}
	for _, c := range s.core.engine.Categories() {
		list = append(list, category(c))
	}
	if s.core.startHelper != nil {
		for _, c := range s.core.adminCategories {
			list = append(list, category(c))
		}
	}
	return list, nil
}

// CleanProgress is sent while a preview is made or a cleanup runs.
type CleanProgress struct {
	Items int64 `json:"items"`
	Bytes int64 `json:"bytes"`
}

// watch reports progress until the returned function is called.
func (c *Core) watch(p *cleaner.Progress) (stop func()) {
	done := make(chan struct{})
	var ticker sync.WaitGroup
	ticker.Go(func() {
		tick := time.NewTicker(progressEvery)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				c.host.Emit(EventCleanProgress, CleanProgress{Items: p.Items.Load(), Bytes: p.Bytes.Load()})
			}
		}
	})
	return func() { close(done); ticker.Wait() }
}

// BinInfo is what one drive's Recycle Bin holds.
type BinInfo struct {
	Drive string `json:"drive"`
	Items int64  `json:"items"`
	Size  int64  `json:"size"`
}

// Found is what a preview holds for one category.
type Found struct {
	Category string    `json:"category"`
	Files    int64     `json:"files"`
	Size     int64     `json:"size"`
	Notes    []string  `json:"notes"`
	Bins     []BinInfo `json:"bins"`
	Here     bool      `json:"here"` // the drive has a place for this
}

// Preview describes everything that could be cleaned.
type Preview struct {
	Number int     `json:"number"`
	Found  []Found `json:"found"`
}

var (
	errBusy       = errors.New("Another cleanup is still running. Wait for it to finish, then try again.")
	errOldPreview = errors.New("This preview is out of date. Check again to continue.")
	errStopped    = errors.New("Stopped. Nothing was removed.")
)

func cleanError(err error) error {
	switch {
	case errors.Is(err, settings.ErrDamaged):
		return errDamagedSettings
	case errors.Is(err, context.Canceled):
		return errStopped
	case errors.Is(err, cleaner.ErrAlreadyUsed), errors.Is(err, cleaner.ErrNotConfirmed), errors.Is(err, cleaner.ErrUnknownCategory):
		return errOldPreview
	}
	return fmt.Errorf("Something went wrong, so nothing was removed. Try again, or restart the app. Details: %w", err)
}

// begin makes the current work stoppable. The caller must hold core.busy.
func (s *CleanService) begin() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	return ctx, func() {
		cancel()
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
	}
}

// Check looks for files that can be cleaned on one drive, such as `C:\`. It
// changes nothing. Any earlier preview stops being valid.
func (s *CleanService) Check(drive string) (*Preview, error) {
	if s.core.problem != nil {
		return nil, s.core.problem
	}
	// Without this, an empty drive would mean all of them.
	if len(drive) != 3 || filepath.VolumeName(drive)+`\` != drive {
		return nil, errors.New("Choose a drive on the Home screen first.")
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	ctx, end := s.begin()
	defer end()
	s.mu.Lock()
	delete(s.previews, s.user)
	s.mu.Unlock()

	var ids []string
	for _, c := range s.core.engine.Categories() {
		ids = append(ids, c.ID)
	}
	progress := new(cleaner.Progress)
	stop := s.core.watch(progress)
	p, err := s.core.engine.ScanDrive(ctx, ids, drive, progress)
	stop()
	if err != nil {
		return nil, cleanError(err)
	}
	return s.hold(p, &s.user), nil
}

// hold keeps a preview until it is used or replaced by a newer one of its kind.
func (s *CleanService) hold(p *cleaner.Preview, latest *int) *Preview {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.previews, *latest)
	s.number++
	*latest = s.number
	s.previews[s.number] = p
	return &Preview{Number: s.number, Found: found(p)}
}

func found(p *cleaner.Preview) []Found {
	list := []Found{}
	for _, f := range p.Found {
		row := Found{Category: f.Category.ID, Files: f.Files, Size: f.Size, Notes: append([]string{}, f.Notes...), Bins: []BinInfo{}, Here: f.Here}
		for _, b := range f.Bins {
			row.Bins = append(row.Bins, BinInfo(b))
		}
		list = append(list, row)
	}
	return list
}

func (s *CleanService) previewOf(number int) (*cleaner.Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.previews[number]
	if p == nil {
		return nil, errOldPreview
	}
	return p, nil
}

// PathRow is one file in a preview or one skipped item in the results.
type PathRow struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Reason string `json:"reason"`
}

// PathPage is one page of paths.
type PathPage struct {
	Rows  []PathRow `json:"rows"`
	Total int       `json:"total"`
}

// Files returns one page of the files that a preview lists for a category.
func (s *CleanService) Files(number int, category string, offset, limit int) (*PathPage, error) {
	if s.isAdmin(number) {
		return s.adminFiles(category, offset, limit)
	}
	p, err := s.previewOf(number)
	if err != nil {
		return nil, err
	}
	f, ok := p.Get(category)
	if !ok {
		return nil, errOldPreview
	}
	page := &PathPage{Rows: []PathRow{}, Total: f.Listed()}
	for _, file := range f.List(offset, min(limit, maxPage)) {
		page.Rows = append(page.Rows, PathRow{Path: file.Path, Size: file.Size})
	}
	return page, nil
}

// Report is what a cleanup did in one category.
type Report struct {
	Category string `json:"category"`
	Removed  int64  `json:"removed"`
	Freed    int64  `json:"freed"`
	Skipped  int    `json:"skipped"`
}

// Results is what a whole cleanup did.
type Results struct {
	Number    int      `json:"number"`
	Freed     int64    `json:"freed"`
	Reports   []Report `json:"reports"`
	Cancelled bool     `json:"cancelled"`
	Problem   string   `json:"problem"`
}

// Clean removes what the preview lists for the chosen categories. Calling it is
// the user's confirmation. The Recycle Bin has one of its own, because it holds
// files that the user deleted themselves.
func (s *CleanService) Clean(number int, categories []string, emptyBin bool) (*Results, error) {
	if s.isAdmin(number) {
		return s.cleanAdmin(number, categories)
	}
	p, err := s.previewOf(number)
	if err != nil {
		return nil, err
	}
	if slices.Contains(categories, cleaner.RecycleBin) != emptyBin {
		return nil, errors.New("Emptying the Recycle Bin needs its own confirmation. Nothing was removed.")
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	confirmed, err := p.Confirm(categories)
	if err != nil {
		return nil, cleanError(err)
	}
	ctx, end := s.begin()
	defer end()
	progress := new(cleaner.Progress)
	stop := s.core.watch(progress)
	r, err := s.core.engine.Clean(ctx, confirmed, progress)
	stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.previews, number)
	if err != nil {
		return nil, cleanError(err)
	}
	skipped := map[string][]cleaner.Skipped{}
	for _, c := range r.Reports {
		skipped[c.Category.ID] = c.Skipped
	}
	s.skipped[number] = skipped
	return results(number, r), nil
}

func results(number int, r *cleaner.Results) *Results {
	out := &Results{Number: number, Freed: r.Freed(), Reports: []Report{}, Cancelled: r.Cancelled, Problem: r.Problem}
	for _, c := range r.Reports {
		out.Reports = append(out.Reports, Report{Category: c.Category.ID, Removed: c.Removed, Freed: c.Freed, Skipped: len(c.Skipped)})
	}
	return out
}

// Skipped returns one page of the items that a cleanup left in place.
func (s *CleanService) Skipped(number int, category string, offset, limit int) (*PathPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, ok := s.skipped[number][category]
	if !ok {
		return nil, errOldPreview
	}
	start := min(max(offset, 0), len(all))
	page := &PathPage{Rows: []PathRow{}, Total: len(all)}
	for _, item := range all[start:min(start+max(min(limit, maxPage), 0), len(all))] {
		page.Rows = append(page.Rows, PathRow{Path: item.Path, Reason: item.Reason})
	}
	return page, nil
}

// Cancel stops the running check or cleanup after the current file.
func (s *CleanService) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}
