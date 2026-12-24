package app

import (
	"errors"
	"path/filepath"

	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/scanner"
	"laytzpc-cleaner/internal/winapi"
)

// RecycleService moves files that the user picked to the Recycle Bin.
type RecycleService struct {
	core  *Core
	scans *ScanService

	number  int // both are only used while core.busy is held
	pending []pending
}

type pending struct {
	scan int
	id   int32
	item safety.Item
}

// NewRecycleService creates the service.
func NewRecycleService(core *Core, scans *ScanService) *RecycleService {
	return &RecycleService{core: core, scans: scans}
}

// maxRecycle keeps one confirmation small enough to read.
const maxRecycle = 1000

// RecycleFile is one file in the confirmation.
type RecycleFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Synced  bool   `json:"synced"`  // recycling it also removes it from the cloud
	Blocked string `json:"blocked"` // why it will be left alone, or ""
}

// RecyclePlan is what the user must confirm.
type RecyclePlan struct {
	Number int           `json:"number"`
	Files  []RecycleFile `json:"files"`
	Count  int           `json:"count"` // files that will be moved
	Size   int64         `json:"size"`
	Synced int           `json:"synced"`
}

// Prepare looks at the picked files again and returns what would be moved.
func (s *RecycleService) Prepare(scan int, ids []int32) (*RecyclePlan, error) {
	if len(ids) == 0 || len(ids) > maxRecycle {
		return nil, errors.New("Choose between 1 and 1,000 files.")
	}
	result, err := s.scans.resultOf(scan)
	if err != nil {
		return nil, err
	}
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	d, err := s.core.deleter()
	if err != nil {
		return nil, err
	}
	roots := safety.NewExcludes(s.core.synced())
	s.number++
	s.pending = nil
	plan := &RecyclePlan{Number: s.number, Files: []RecycleFile{}}
	seen := map[int32]bool{}
	for _, id := range ids {
		f, ok := result.ByID(id)
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		path := filepath.Join(f.Folder, f.Name)
		item, reason := look(d, f, path)
		row := RecycleFile{Path: path, Size: f.SizeOnDisk, Blocked: reason, Synced: f.Cloud || roots.Covers(path)}
		if reason == "" {
			s.pending = append(s.pending, pending{scan, id, item})
			plan.Count++
			plan.Size += item.SizeOnDisk
			if row.Synced {
				plan.Synced++
			}
		}
		plan.Files = append(plan.Files, row)
	}
	return plan, nil
}

// look checks that a picked file is still the one that the scan showed.
func look(d *safety.Deleter, f scanner.File, path string) (safety.Item, string) {
	item, reason := d.Look(path)
	if reason == "" && (item.Size != f.Size || !winapi.FileTimeToTime(item.Modified).Equal(f.Modified)) {
		reason = "It changed since the scan. Scan again to see the current file."
	}
	return item, reason
}

// RecycleResults is what happened to the picked files.
type RecycleResults struct {
	Moved   int          `json:"moved"`
	Size    int64        `json:"size"`
	Skipped []PathRow    `json:"skipped"`
	Problem string       `json:"problem"`
	Summary *ScanSummary `json:"summary"` // the scan without the moved files
}

// Move carries out a plan that the user confirmed. A plan works only once.
func (s *RecycleService) Move(number int) (*RecycleResults, error) {
	if !s.core.busy.TryLock() {
		return nil, errBusy
	}
	defer s.core.busy.Unlock()
	if number != s.number || len(s.pending) == 0 {
		return nil, errOldPreview
	}
	files := s.pending
	s.pending = nil
	d, err := s.core.deleter()
	if err != nil {
		return nil, err
	}
	log, err := s.core.log.Start()
	if err != nil {
		return nil, errors.New("The log couldn't be written, so nothing was moved. Check that your drive isn't full, then try again.")
	}
	out := &RecycleResults{Skipped: []PathRow{}}
	for _, f := range files {
		done := d.Recycle(f.item, s.core.recycler)
		line := logger.Entry{Category: "big-files", Path: f.item.Path, Size: f.item.SizeOnDisk, Result: logger.Recycled, Reason: done.Reason}
		if done.Done {
			out.Moved++
			out.Size += f.item.SizeOnDisk
			s.scans.forget(f.scan, f.id)
		} else {
			line.Result = logger.Skipped
			out.Skipped = append(out.Skipped, PathRow{Path: f.item.Path, Size: f.item.SizeOnDisk, Reason: done.Reason})
		}
		if err := log.Write(line); err != nil {
			out.Problem = "Stopped early because the log couldn't be written."
			break
		}
	}
	if err := log.Close(false); err != nil && out.Problem == "" {
		out.Problem = "The end of this action couldn't be written to the log."
	}
	if r, err := s.scans.resultOf(files[0].scan); err == nil {
		out.Summary = summarize(files[0].scan, r)
	}
	return out, nil
}

func (s *ScanService) forget(scan int, id int32) {
	if r, err := s.resultOf(scan); err == nil {
		r.Forget(id)
	}
}
