// Package app connects the engine to the user interface. The UI refers to files
// and folders by scan and ID, never by path.
package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"laytzpc-cleaner/internal/appinfo"
	"laytzpc-cleaner/internal/scanner"
	"laytzpc-cleaner/internal/winapi"
)

// Host is what the service needs from the desktop shell.
type Host interface {
	Emit(event string, data any)
	ChooseFolder(title string) (string, error)
	ChooseFile(title string) (string, error)
	CopyText(text string) bool
	Quit()
}

// Events sent to the UI.
const (
	EventScanProgress  = "scan:progress"
	EventScanFinished  = "scan:finished"
	EventCleanProgress = "clean:progress"
	EventAdminEnded    = "clean:admin-ended"
)

const (
	progressEvery = 200 * time.Millisecond
	maxPage       = 500
)

// ScanService is what the UI can call to scan and look at results.
type ScanService struct {
	core *Core
	host Host

	mu      sync.Mutex
	number  int // goes up with every scan, so old IDs can't be used by mistake
	cancel  context.CancelFunc
	results map[string]scanned // the latest scan of each drive, such as `C:\`
}

type scanned struct {
	number int
	result *scanner.Result
}

func driveOf(root string) string { return strings.ToUpper(root[:3]) }

// NewScanService creates the service.
func NewScanService(core *Core) *ScanService {
	return &ScanService{core: core, host: core.host, results: map[string]scanned{}}
}

// Info names the app.
type Info struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	WindowsDrive string `json:"windowsDrive"` // such as `C:\`
}

// Info returns the app's name and version, and the drive that Windows is on.
func (s *ScanService) Info() Info {
	i := Info{Name: appinfo.Name, Version: appinfo.Version, WindowsDrive: `C:\`}
	if folder, err := winapi.WindowsFolder(); err == nil && len(folder) >= 3 {
		i.WindowsDrive = folder[:3]
	}
	return i
}

// Drive is a drive the user can scan.
type Drive struct {
	Root      string `json:"root"`
	Label     string `json:"label"`
	Removable bool   `json:"removable"`
	Total     int64  `json:"total"`
	Free      int64  `json:"free"`
}

// Drives lists fixed and removable drives that are ready. Network drives are
// not supported, so they are left out.
func (s *ScanService) Drives() ([]Drive, error) {
	all, err := winapi.Drives()
	if err != nil {
		return nil, plain(err)
	}
	drives := []Drive{}
	for _, d := range all {
		if d.Ready && (d.Kind == winapi.DriveFixed || d.Kind == winapi.DriveRemovable) {
			drives = append(drives, Drive{Root: d.Root, Label: d.Label, Removable: d.Kind == winapi.DriveRemovable, Total: d.Total, Free: d.Free})
		}
	}
	return drives, nil
}

// ChooseFolder asks the user for a folder. It returns "" if they cancel.
func (s *ScanService) ChooseFolder() (string, error) {
	return s.host.ChooseFolder("Choose a folder to scan")
}

// ScanProgress is sent while a scan runs.
type ScanProgress struct {
	Scan       int    `json:"scan"`
	Files      int64  `json:"files"`
	SizeOnDisk int64  `json:"sizeOnDisk"`
	Folder     string `json:"folder"`
}

// ScanSummary describes a finished scan.
type ScanSummary struct {
	Scan       int     `json:"scan"`
	Root       string  `json:"root"`
	Incomplete bool    `json:"incomplete"`
	Files      int64   `json:"files"`
	Folders    int64   `json:"folders"`
	SizeOnDisk int64   `json:"sizeOnDisk"`
	Skipped    int     `json:"skipped"`
	Seconds    float64 `json:"seconds"`
}

// StartScan starts scanning a folder and returns the scan's number. Any scan
// that is still running is cancelled and its results are dropped. So are earlier
// results for the same drive, but those for other drives stay.
func (s *ScanService) StartScan(path string) (int, error) {
	root, err := scanner.ResolveRoot(path)
	if err != nil {
		return 0, plain(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.number++
	number := s.number
	s.cancel = cancel
	delete(s.results, driveOf(root))
	s.mu.Unlock()
	go s.run(ctx, cancel, number, root)
	return number, nil
}

func (s *ScanService) run(ctx context.Context, cancel context.CancelFunc, number int, root string) {
	defer cancel()
	scan := new(scanner.Scan)
	stop := make(chan struct{})
	var ticker sync.WaitGroup
	ticker.Go(func() {
		tick := time.NewTicker(progressEvery)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				p := scan.Progress()
				s.host.Emit(EventScanProgress, ScanProgress{Scan: number, Files: p.Files, SizeOnDisk: p.SizeOnDisk, Folder: p.Folder})
			}
		}
	})
	result, err := scan.Run(ctx, root)
	close(stop)
	ticker.Wait()

	s.mu.Lock()
	current := number == s.number
	if current {
		s.cancel = nil
		if err == nil {
			s.results[driveOf(root)] = scanned{number, result}
		}
	}
	s.mu.Unlock()
	if !current {
		return // a newer scan has started
	}
	finished := ScanFinished{Scan: number}
	if err != nil {
		finished.Error = plain(err).Error()
	} else {
		finished.Summary = summarize(number, result)
	}
	s.host.Emit(EventScanFinished, finished)
}

// ScanFinished is sent once when a scan ends. Either Summary or Error is set.
type ScanFinished struct {
	Scan    int          `json:"scan"`
	Summary *ScanSummary `json:"summary"`
	Error   string       `json:"error"`
}

func summarize(number int, r *scanner.Result) *ScanSummary {
	return &ScanSummary{Scan: number, Root: r.Root, Incomplete: r.Incomplete, Files: r.TotalFiles(),
		Folders: r.TotalFolders(), SizeOnDisk: r.TotalOnDisk(), Skipped: len(r.Skipped), Seconds: r.Took.Seconds()}
}

// CancelScan stops the running scan. Results so far are kept.
func (s *ScanService) CancelScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

var errOldScan = errors.New("These results are out of date. Scan again to continue.")

// resultOf returns the results of a scan, if no newer scan replaced them.
func (s *ScanService) resultOf(scan int) (*scanner.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.results {
		if r.number == scan {
			return r.result, nil
		}
	}
	return nil, errOldScan
}

// FileQuery selects and sorts files.
type FileQuery struct {
	MinSize       int64  `json:"minSize"`
	Kind          string `json:"kind"`
	OlderThanDays int    `json:"olderThanDays"`
	Search        string `json:"search"`
	Sort          string `json:"sort"`
	Ascending     bool   `json:"ascending"`
}

// FileRow is one file in the Big Files table.
type FileRow struct {
	ID         int32  `json:"id"`
	Name       string `json:"name"`
	Folder     string `json:"folder"`
	Kind       string `json:"kind"`
	Size       int64  `json:"size"`
	SizeOnDisk int64  `json:"sizeOnDisk"`
	Modified   int64  `json:"modified"` // milliseconds since 1970, or 0 if unknown
	OnlineOnly bool   `json:"onlineOnly"`
	Cloud      bool   `json:"cloud"`
	RepeatLink bool   `json:"repeatLink"`
	Blocked    string `json:"blocked"` // why this file can't be recycled, or ""
}

// FilePage is one page of files, with totals for every match.
type FilePage struct {
	Rows       []FileRow `json:"rows"`
	Total      int       `json:"total"`
	SizeOnDisk int64     `json:"sizeOnDisk"`
}

// Files returns one page of the files that match a query.
func (s *ScanService) Files(scan int, q FileQuery, offset, limit int) (*FilePage, error) {
	r, err := s.resultOf(scan)
	if err != nil {
		return nil, err
	}
	files, total, size := r.Files(scanner.Query{MinSize: q.MinSize, Kind: scanner.Kind(q.Kind),
		OlderThanDays: q.OlderThanDays, Search: q.Search, Sort: scanner.SortKey(q.Sort), Ascending: q.Ascending},
		offset, min(limit, maxPage))
	page := &FilePage{Rows: make([]FileRow, 0, len(files)), Total: total, SizeOnDisk: size}
	blocked := s.core.blocked()
	for _, f := range files {
		row := FileRow{ID: f.ID, Name: f.Name, Folder: f.Folder, Kind: string(f.Kind), Size: f.Size,
			SizeOnDisk: f.SizeOnDisk, OnlineOnly: f.OnlineOnly, Cloud: f.Cloud, RepeatLink: f.RepeatLink}
		if !f.Modified.IsZero() {
			row.Modified = f.Modified.UnixMilli()
		}
		row.Blocked = blocked(f)
		page.Rows = append(page.Rows, row)
	}
	return page, nil
}

// FolderRow is one folder in the folder tree.
type FolderRow struct {
	ID         int32  `json:"id"`
	Name       string `json:"name"`
	SizeOnDisk int64  `json:"sizeOnDisk"`
	Files      int64  `json:"files"`
	Subfolders int    `json:"subfolders"`
}

// FolderPage is one page of subfolders.
type FolderPage struct {
	Rows  []FolderRow `json:"rows"`
	Total int         `json:"total"`
}

// Subfolders returns one page of a folder's subfolders, largest first. The
// scanned folder itself has ID 0.
func (s *ScanService) Subfolders(scan int, folder int32, offset, limit int) (*FolderPage, error) {
	r, err := s.resultOf(scan)
	if err != nil {
		return nil, err
	}
	folders, total := r.Subfolders(folder, offset, min(limit, maxPage))
	page := &FolderPage{Rows: make([]FolderRow, 0, len(folders)), Total: total}
	for _, f := range folders {
		page.Rows = append(page.Rows, FolderRow(f))
	}
	return page, nil
}

// SkippedFolder is a folder that couldn't be read.
type SkippedFolder struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// SkippedFolders lists the folders that couldn't be read.
func (s *ScanService) SkippedFolders(scan int) ([]SkippedFolder, error) {
	r, err := s.resultOf(scan)
	if err != nil {
		return nil, err
	}
	list := make([]SkippedFolder, 0, len(r.Skipped))
	for _, f := range r.Skipped {
		list = append(list, SkippedFolder(f))
	}
	return list, nil
}

// Item points at a file or folder in a scan.
type Item struct {
	Scan   int   `json:"scan"`
	ID     int32 `json:"id"`
	Folder bool  `json:"folder"`
}

func (s *ScanService) path(item Item) (string, error) {
	r, err := s.resultOf(item.Scan)
	if err != nil {
		return "", err
	}
	find := r.FilePath
	if item.Folder {
		find = r.DirPath
	}
	path, ok := find(item.ID)
	if !ok {
		return "", errOldScan
	}
	return path, nil
}

// ShowInExplorer opens File Explorer with the item selected.
func (s *ScanService) ShowInExplorer(item Item) error {
	path, err := s.path(item)
	if err != nil {
		return err
	}
	if winapi.ShowInExplorer(path) != nil {
		return errors.New("File Explorer couldn't open this location. It may have been moved or deleted since the scan.")
	}
	return nil
}

// CopyPath puts the item's full path on the clipboard.
func (s *ScanService) CopyPath(item Item) error {
	path, err := s.path(item)
	if err != nil {
		return err
	}
	if !s.host.CopyText(path) {
		return errors.New("The path couldn't be copied. Another program may be using the clipboard. Try again.")
	}
	return nil
}
