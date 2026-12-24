package app

import (
	"errors"
	"slices"
	"strings"
	"sync"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/developer"
	"laytzpc-cleaner/internal/logger"
)

// HistoryService shows earlier cleanups from the log.
type HistoryService struct {
	core *Core

	mu   sync.Mutex
	list []*logger.Past
}

// NewHistoryService creates the service.
func NewHistoryService(core *Core) *HistoryService { return &HistoryService{core: core} }

// PastPart is one category of an earlier cleanup.
type PastPart struct {
	Name      string `json:"name"`
	Removed   int64  `json:"removed"`
	Freed     int64  `json:"freed"`
	Moved     int64  `json:"moved"` // to the Recycle Bin
	MovedSize int64  `json:"movedSize"`
	Skipped   int64  `json:"skipped"`
	Tool      bool   `json:"tool"` // an outside tool did it, so there is no file count
}

// PastCleanup is one earlier cleanup.
type PastCleanup struct {
	ID    string     `json:"id"`
	Start int64      `json:"start"` // milliseconds since 1970
	State string     `json:"state"` // finished, cancelled, running or interrupted
	Parts []PastPart `json:"parts"`
}

// History is every cleanup that is still in the log, newest first.
type History struct {
	Cleanups []PastCleanup `json:"cleanups"`
	Unread   int           `json:"unread"` // lines that couldn't be read
}

var errNoHistory = errors.New("The history couldn't be read. Close other programs that may have the log open, then try again.")

// Load reads the log again.
func (s *HistoryService) Load() (*History, error) {
	idle := s.core.busy.TryLock()
	if idle {
		s.core.busy.Unlock()
	}
	list, unread, err := s.core.log.History()
	if err != nil {
		return nil, errNoHistory
	}
	names := s.core.names()
	out := &History{Cleanups: []PastCleanup{}, Unread: unread}
	for i, p := range list {
		c := PastCleanup{ID: p.Session, Start: p.Start.UnixMilli(), State: string(p.End), Parts: []PastPart{}}
		if c.State == "" {
			if c.State = "interrupted"; i == 0 && !idle {
				c.State = "running"
			}
		}
		for _, part := range p.Parts {
			name := names[part.Category]
			if name == "" {
				name = part.Category
			}
			c.Parts = append(c.Parts, PastPart{name, part.Removed, part.Freed, part.Moved, part.MovedSize, part.Skipped, part.Ran})
		}
		out.Cleanups = append(out.Cleanups, c)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = list
	return out, nil
}

// Lines returns one page of what a cleanup removed, or of what it left in place.
func (s *HistoryService) Lines(id string, skipped bool, offset, limit int) (*PathPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.list, func(p *logger.Past) bool { return p.Session == id })
	if i < 0 {
		return nil, errNoHistory
	}
	entries, total, err := s.list[i].Lines(skipped, offset, min(limit, maxPage))
	if err != nil {
		return nil, errNoHistory
	}
	page := &PathPage{Rows: []PathRow{}, Total: total}
	for _, e := range entries {
		row := PathRow{Path: e.Path, Size: e.Size, Reason: e.Reason}
		if e.Items == 0 && e.Result == logger.Deleted {
			row.Path = strings.TrimSuffix(row.Path, `\`) + `\` // shows that it was a folder
		}
		page.Rows = append(page.Rows, row)
	}
	return page, nil
}

// names returns what each category in the log is called on screen.
func (c *Core) names() map[string]string {
	names := map[string]string{cleaner.NodeModules: "node_modules folders", logBigFiles: "Big files", logBackups: "Large backups"}
	if c.engine != nil {
		for _, category := range slices.Concat(c.engine.Categories(), c.adminCategories) {
			names[category.ID] = category.Name
		}
	}
	for _, cache := range developer.Caches {
		names[string(cache.ID)] = cache.Name
	}
	return names
}
