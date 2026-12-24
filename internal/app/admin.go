package app

import (
	"errors"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/helper"
	"laytzpc-cleaner/internal/logger"
)

// admin is the connection to the admin helper and its latest preview. It is
// only replaced while core.busy is held.
type admin struct {
	client   *helper.Client // nil if the helper isn't running
	number   int            // the preview's number, or 0
	snapshot string
}

// end closes the helper and waits until the connection is gone.
func (a admin) end() {
	a.client.Close()
	<-a.client.Done()
}

var (
	errDeclined   = errors.New("You didn't give admin permission, so these two weren't checked. Everything else still works.")
	errNoHelper   = errors.New("A part of this app is missing: laytzpc-cleaner-helper.exe. Put it back next to the app, or download the app again.")
	errHelperGone = errors.New("Admin permission has ended. It ends after a cleanup, or after 10 minutes without use. Check again to continue.")
)

func adminError(err error) error {
	switch {
	case errors.Is(err, helper.ErrDeclined):
		return errDeclined
	case errors.Is(err, helper.ErrMissing):
		return errNoHelper
	case errors.Is(err, helper.ErrClosed):
		return errHelperGone
	case errors.Is(err, helper.ErrSnapshot):
		return errOldPreview
	case errors.Is(err, helper.ErrCancelled):
		return errStopped
	}
	return errors.New("The admin part of this app couldn't do this. Nothing was removed. Try again, or restart the app.")
}

func (s *CleanService) isAdmin(number int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return number != 0 && number == s.admin.number
}

// connect returns the running helper, or starts one. Starting it shows the
// Windows admin prompt.
func (s *CleanService) connect() (*helper.Client, error) {
	s.mu.Lock()
	client := s.admin.client
	s.mu.Unlock()
	if client != nil {
		select {
		case <-client.Done():
		default:
			return client, nil
		}
	}
	client, err := s.core.startHelper()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.admin = admin{client: client}
	s.mu.Unlock()
	go func() {
		<-client.Done()
		s.mu.Lock()
		current := s.admin.client == client
		if current {
			s.admin = admin{}
		}
		s.mu.Unlock()
		if current {
			s.core.host.Emit(EventAdminEnded, true)
		}
	}()
	return client, nil
}

// CheckAdmin looks for files that need admin permission to clean. It changes
// nothing. The first time, Windows asks for permission.
func (s *CleanService) CheckAdmin() (*Preview, error) {
	if s.core.problem != nil {
		return nil, s.core.problem
	}
	if s.core.startHelper == nil {
		return nil, errNoHelper
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	excludes, err := s.core.excludes()
	if err != nil {
		return nil, errDamagedSettings
	}
	ctx, end := s.begin()
	defer end()
	client, err := s.connect()
	if err != nil {
		return nil, adminError(err)
	}
	if ctx.Err() != nil { // cancelled while the prompt was open
		s.EndAdmin()
		return nil, errStopped
	}
	var ids []string
	for _, c := range s.core.adminCategories {
		ids = append(ids, c.ID)
	}
	progress := new(cleaner.Progress)
	stop := s.core.watch(progress)
	snapshot, found, err := client.Scan(ctx, ids, excludes, progress)
	stop()
	if err != nil {
		return nil, adminError(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.number++
	s.admin = admin{client: client, number: s.number, snapshot: snapshot}
	p := &Preview{Number: s.number, Found: []Found{}}
	for _, f := range found {
		p.Found = append(p.Found, Found{Category: f.Category, Files: f.Files, Size: f.Size, Notes: append([]string{}, f.Notes...), Bins: []BinInfo{}, Here: true})
		for _, note := range f.Notes {
			_ = s.core.log.Note(f.Category, note)
		}
	}
	return p, nil
}

func (s *CleanService) currentAdmin() admin {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.admin
}

func (s *CleanService) adminFiles(category string, offset, limit int) (*PathPage, error) {
	a := s.currentAdmin()
	if a.client == nil {
		return nil, errHelperGone
	}
	files, total, err := a.client.Files(a.snapshot, category, offset, min(limit, maxPage))
	if err != nil {
		return nil, adminError(err)
	}
	page := &PathPage{Rows: []PathRow{}, Total: total}
	for _, f := range files {
		page.Rows = append(page.Rows, PathRow{Path: f.Path, Size: f.Size})
	}
	return page, nil
}

// cleanAdmin lets the helper clean its own snapshot. This side only writes the
// log, one line for each file, before the helper goes on to the next.
func (s *CleanService) cleanAdmin(number int, categories []string) (*Results, error) {
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	a := s.currentAdmin()
	if a.client == nil {
		return nil, errHelperGone
	}
	excludes, err := s.core.excludes()
	if err != nil {
		return nil, errDamagedSettings
	}
	log, err := s.core.log.Start()
	if err != nil {
		return nil, errors.New("The log couldn't be written, so nothing was removed. Check that your drive isn't full, then try again.")
	}
	ctx, end := s.begin()
	defer end()
	progress := new(cleaner.Progress)
	stop := s.core.watch(progress)
	r, err := a.client.Clean(ctx, a.snapshot, categories, excludes, progress, func(e logger.Entry) error { return log.Write(e) })
	stop()
	a.end() // the helper's work is done, whatever happened
	started := err == nil || errors.Is(err, helper.ErrClosed)
	logErr := log.Close(!started || err != nil || r.Cancelled)
	if !started {
		return nil, adminError(err)
	}
	out := &Results{Number: number, Reports: []Report{}, Cancelled: r.Cancelled, Problem: r.Problem}
	if err != nil {
		out.Problem = "The admin part of this app closed before it was done. This is what it had removed. Restart the PC if Windows Update has problems afterwards."
	} else if logErr != nil && out.Problem == "" {
		out.Problem = "The end of the cleanup couldn't be written to the log."
	}
	skipped := map[string][]cleaner.Skipped{}
	for _, c := range r.Reports {
		out.Freed += c.Freed
		out.Reports = append(out.Reports, Report{Category: c.Category, Removed: c.Removed, Freed: c.Freed, Skipped: len(r.Skipped[c.Category])})
		skipped[c.Category] = r.Skipped[c.Category]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.skipped[number] = skipped
	s.admin.number, s.admin.snapshot = 0, ""
	return out, nil
}

// EndAdmin closes the helper. The UI calls it when a cleanup is over, even if
// it didn't include an admin category.
func (s *CleanService) EndAdmin() {
	if a := s.currentAdmin(); a.client != nil {
		a.end()
	}
}
