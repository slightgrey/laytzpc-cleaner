package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"laytzpc-cleaner/internal/helper"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/testutil"
)

const cl = testutil.Cluster

// pretendBin is a folder inside the test folder. Tests never use the real
// Recycle Bin.
type pretendBin struct {
	folder  string
	fail    error
	emptied int
}

func (b *pretendBin) Recycle(path string, _ int64) error {
	if b.fail != nil {
		return b.fail
	}
	return os.Rename(path, filepath.Join(b.folder, filepath.Base(path)))
}
func (b *pretendBin) Holds(path string) bool {
	return strings.EqualFold(filepath.Dir(path), b.folder)
}
func (b *pretendBin) Contents(drive string) (safety.BinContents, error) {
	files, err := os.ReadDir(b.folder)
	return safety.BinContents{Drive: drive, Items: int64(len(files)), Size: int64(len(files)) * cl}, err
}
func (b *pretendBin) Empty(string) error { b.emptied++; return nil }

type core struct {
	*Core
	home    string
	bin     *pretendBin
	prompts *int  // how often the admin prompt was shown
	decline *bool // whether the user says no to it
}

// testDrive is the drive of the temporary folder.
func testDrive() string { return strings.ToUpper(os.TempDir()[:1]) + `:\` }

// testCore is the whole app with its environment inside a temporary folder.
func testCore(t *testing.T, h *fakeHost) *core {
	t.Helper()
	home := testutil.Dir(t)
	local := testutil.Folder(t, home, "Local")
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("TEMP", testutil.Folder(t, local, "Temp"))
	bin := &pretendBin{folder: testutil.Folder(t, home, "Bin")}
	t.Setenv("PATH", testutil.Folder(t, home, "Tools")) // no real tool can be found
	prompts, decline := 0, false
	start := func() (*helper.Client, error) {
		if prompts++; decline {
			return nil, helper.ErrDeclined
		}
		engine, err := helper.NewEngine(func() (string, error) { return filepath.Join(home, "Windows"), nil }, nil)
		if err != nil {
			return nil, err
		}
		app, other := net.Pipe()
		go helper.Serve(context.Background(), other, engine, time.Minute)
		client := helper.NewClient(app)
		t.Cleanup(client.Close)
		return client, nil
	}
	parts := Parts{DataFolder: filepath.Join(local, "LaytzPC Cleaner"), Recycler: bin, Bin: bin, Helper: start, Locate: func(data string) (safety.Locations, error) {
		l, err := safety.ThisPC(data)
		l.AppDataRoots, l.UserProfiles = nil, "" // test folders are inside AppData
		return l, err
	}}
	return &core{NewCore(h, parts), home, bin, &prompts, &decline}
}

func (c *core) old(t *testing.T, parts ...string) string {
	t.Helper()
	path := testutil.File(t, cl, append([]string{c.home, "Local"}, parts...)...)
	testutil.Age(t, path, 100, 100)
	return path
}

func TestCleanThroughTheService(t *testing.T) {
	c := testCore(t, &fakeHost{})
	a := c.old(t, "Temp", "a.tmp")
	c.old(t, "Google", "Chrome", "User Data", "Default", "Cache", "f_1")
	s := NewCleanService(c.Core)
	cats, err := s.Categories()
	if err != nil || len(cats) != 7 {
		t.Fatalf("got %+v, %v", cats, err)
	}
	p, err := s.Check(testDrive())
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.Files(p.Number, "user-temp", 0, 10)
	if err != nil || page.Total != 1 || page.Rows[0].Path != a || page.Rows[0].Size != cl {
		t.Fatalf("got %+v, %v", page, err)
	}
	if _, err := s.Clean(p.Number+1, []string{"user-temp"}, false); err != errOldPreview {
		t.Fatalf("made-up preview: got %v", err)
	}
	for _, try := range []struct {
		ids   []string
		empty bool
	}{{[]string{"recycle-bin"}, false}, {[]string{"user-temp"}, true}, {[]string{a}, false}, {[]string{}, false}} {
		if _, err := s.Clean(p.Number, try.ids, try.empty); err == nil {
			t.Errorf("%+v should be refused", try)
		}
	}
	if !testutil.Exists(a) || c.bin.emptied != 0 {
		t.Fatal("refused requests must not change anything")
	}
	locked := c.old(t, "Temp", "locked.tmp")
	if p, err = s.Check(testDrive()); err != nil {
		t.Fatal(err)
	}
	testutil.Lock(t, locked)
	r, err := s.Clean(p.Number, []string{"user-temp"}, false)
	if err != nil || r.Freed != cl || r.Reports[0].Removed != 1 || r.Reports[0].Skipped != 1 || r.Problem != "" {
		t.Fatalf("got %+v, %v", r, err)
	}
	if page, err = s.Skipped(r.Number, "user-temp", 0, 10); err != nil || page.Rows[0] != (PathRow{Path: locked, Reason: safety.SkipInUse}) {
		t.Fatalf("got %+v, %v", page, err)
	}
	if _, err := s.Clean(p.Number, []string{"user-temp"}, false); err != errOldPreview {
		t.Fatalf("used twice: got %v", err)
	}
}

func TestDamagedSettingsBlockCleanup(t *testing.T) {
	c := testCore(t, &fakeHost{})
	a := c.old(t, "Temp", "a.tmp")
	testutil.File(t, 10, c.home, "Local", "LaytzPC Cleaner", "settings.json")
	s, prefs := NewCleanService(c.Core), NewSettingsService(c.Core)
	if _, err := s.Check(testDrive()); err != errDamagedSettings {
		t.Fatalf("got %v", err)
	}
	if v, err := prefs.Load(); err != nil || !v.Damaged {
		t.Fatalf("got %+v, %v", v, err)
	}
	if _, err := prefs.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Check(testDrive()); err != nil {
		t.Fatal(err)
	}
	if !testutil.Exists(a) {
		t.Fatal("nothing should be gone")
	}
}

func TestExcludeList(t *testing.T) {
	h := &fakeHost{}
	c := testCore(t, h)
	a := c.old(t, "Temp", "mine", "a.tmp")
	prefs := NewSettingsService(c.Core)
	h.answer = filepath.Dir(a)
	for range 2 { // adding it twice changes nothing
		if v, err := prefs.Exclude(true); err != nil || len(v.Excludes) != 1 || v.Excludes[0] != h.answer {
			t.Fatalf("got %+v, %v", v, err)
		}
	}
	p, err := NewCleanService(c.Core).Check(testDrive())
	if err != nil || p.Found[0].Files != 0 {
		t.Fatalf("got %+v, %v", p, err)
	}
	if v, err := prefs.Include(h.answer); err != nil || len(v.Excludes) != 0 {
		t.Fatalf("got %+v, %v", v, err)
	}
}

func TestRecycleThroughTheService(t *testing.T) {
	h := &fakeHost{finished: make(chan ScanFinished, 1)}
	c := testCore(t, h)
	root := testutil.Folder(t, c.home, "Files")
	gone := testutil.File(t, 3*cl, root, "sub", "big.mp4")
	kept := testutil.File(t, 2*cl, root, "mine.mp4")
	disk := testutil.File(t, cl, root, "ext4.vhdx")
	changed := testutil.File(t, cl, root, "changed.zip")
	h.answer = kept
	if _, err := NewSettingsService(c.Core).Exclude(false); err != nil {
		t.Fatal(err)
	}
	scans := NewScanService(c.Core)
	s := NewRecycleService(c.Core, scans)
	sum := scanNow(t, scans, h, root)
	page, err := scans.Files(sum.Scan, FileQuery{Sort: "name", Ascending: true}, 0, 10)
	if err != nil || page.Total != 4 {
		t.Fatalf("got %+v, %v", page, err)
	}
	blocked := map[string]string{}
	var ids []int32
	for _, f := range page.Rows {
		blocked[f.Name] = f.Blocked
		ids = append(ids, f.ID)
	}
	if blocked["big.mp4"] != "" || blocked["mine.mp4"] != safety.SkipExcluded || !strings.Contains(blocked["ext4.vhdx"], "Virtual disks") {
		t.Fatalf("got %v", blocked)
	}
	testutil.File(t, 2*cl, root, "changed.zip")
	plan, err := s.Prepare(sum.Scan, append(ids, 999, ids[0]))
	if err != nil || len(plan.Files) != 4 || plan.Count != 1 || plan.Size != 3*cl || plan.Synced != 0 {
		t.Fatalf("got %+v, %v", plan, err)
	}
	if _, err := s.Move(plan.Number + 1); err != errOldPreview {
		t.Fatalf("made-up plan: got %v", err)
	}
	r, err := s.Move(plan.Number)
	if err != nil || r.Moved != 1 || r.Size != 3*cl || len(r.Skipped) != 0 || r.Summary.Files != 3 || r.Summary.SizeOnDisk != sum.SizeOnDisk-3*cl {
		t.Fatalf("got %+v, %+v, %v", r, r.Summary, err)
	}
	if testutil.Exists(gone) || !testutil.Exists(kept) || !testutil.Exists(disk) || !testutil.Exists(changed) {
		t.Fatal("the wrong files were moved")
	}
	if page, _ := scans.Files(sum.Scan, FileQuery{Search: "big.mp4"}, 0, 10); page.Total != 0 {
		t.Fatal("a moved file should leave the list")
	}
	if folders, _ := scans.Subfolders(sum.Scan, 0, 0, 10); folders.Rows[0].Files != 0 || folders.Rows[0].SizeOnDisk != 0 {
		t.Fatalf("folder totals should change: %+v", folders.Rows[0])
	}
	if _, err := s.Move(plan.Number); err != errOldPreview {
		t.Fatalf("used twice: got %v", err)
	}
}

func TestFilesThatCannotBeRecycledStay(t *testing.T) {
	h := &fakeHost{finished: make(chan ScanFinished, 1)}
	c := testCore(t, h)
	c.bin.fail = errors.New("no")
	root := testutil.Folder(t, c.home, "Files")
	file := testutil.File(t, cl, root, "big.iso")
	scans := NewScanService(c.Core)
	s := NewRecycleService(c.Core, scans)
	sum := scanNow(t, scans, h, root)
	plan, err := s.Prepare(sum.Scan, []int32{0})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Move(plan.Number)
	if err != nil || r.Moved != 0 || len(r.Skipped) != 1 || r.Summary.Files != 1 || !testutil.Exists(file) {
		t.Fatalf("got %+v, %v", r, err)
	}
}

// Rule 8.
func TestSyncedFilesGetAWarning(t *testing.T) {
	h := &fakeHost{finished: make(chan ScanFinished, 1)}
	c := testCore(t, h)
	root := testutil.Folder(t, c.home, "Files")
	testutil.File(t, cl, root, "OneDrive", "a.mp4")
	testutil.File(t, cl, root, "b.mp4")
	c.synced = func() []string { return []string{filepath.Join(root, "OneDrive")} }
	scans := NewScanService(c.Core)
	sum := scanNow(t, scans, h, root)
	plan, err := NewRecycleService(c.Core, scans).Prepare(sum.Scan, []int32{0, 1})
	if err != nil || plan.Count != 2 || plan.Synced != 1 {
		t.Fatalf("got %+v, %v", plan, err)
	}
	for _, f := range plan.Files {
		if f.Synced != strings.HasSuffix(f.Path, "a.mp4") {
			t.Errorf("wrong answer for %s", f.Path)
		}
	}
}

func TestAdminCategories(t *testing.T) {
	c := testCore(t, &fakeHost{})
	a := testutil.File(t, cl, c.home, "Windows", "Temp", "a.tmp")
	testutil.Age(t, a, 100, 100)
	b := testutil.File(t, 2*cl, c.home, "Windows", "SoftwareDistribution", "Download", "b.cab")
	user := c.old(t, "Temp", "u.tmp")
	s := NewCleanService(c.Core)
	for _, cat := range mustCategories(t, s) {
		if cat.Admin && cat.DefaultEnabled {
			t.Errorf("%s should be off by default", cat.ID)
		}
	}
	*c.decline = true
	if _, err := s.CheckAdmin(); err != errDeclined {
		t.Fatalf("got %v", err)
	}
	*c.decline = false
	mine, err := s.Check(testDrive()) // the rest still works
	if err != nil || mine.Found[0].Files != 1 {
		t.Fatalf("got %+v, %v", mine, err)
	}
	p, err := s.CheckAdmin()
	if err != nil || len(p.Found) != 2 || p.Number == mine.Number {
		t.Fatalf("got %+v, %v", p, err)
	}
	if p, err = s.CheckAdmin(); err != nil || *c.prompts != 2 {
		t.Fatalf("checking again must not ask again: %d prompts, %v", *c.prompts, err)
	}
	page, err := s.Files(p.Number, "windows-update", 0, 10)
	if err != nil || page.Rows[0] != (PathRow{Path: b, Size: 2 * cl}) {
		t.Fatalf("got %+v, %v", page, err)
	}
	r, err := s.Clean(p.Number, []string{"windows-temp", "windows-update"}, false)
	if err != nil || r.Freed != 3*cl || r.Problem != "" {
		t.Fatalf("got %+v, %v", r, err)
	}
	if testutil.Exists(a) || testutil.Exists(b) || !testutil.Exists(user) {
		t.Fatal("only the admin files should be gone")
	}
	if _, err := s.Clean(p.Number, []string{"windows-temp"}, false); err == nil {
		t.Fatal("a preview works only once")
	}
	if r, err := s.Clean(mine.Number, []string{"user-temp"}, false); err != nil || r.Freed != cl {
		t.Fatalf("the other preview should still work: %+v, %v", r, err)
	}
	files, _ := filepath.Glob(filepath.Join(c.home, "Local", "LaytzPC Cleaner", "logs", "*.jsonl"))
	log, err := os.ReadFile(files[0])
	if err != nil || !strings.Contains(string(log), "b.cab") || !strings.Contains(string(log), `"category":"windows-temp"`) {
		t.Fatalf("the app should log what the helper did: %s, %v", log, err)
	}
	// The helper has closed, so the next check asks again.
	if _, err := s.CheckAdmin(); err != nil || *c.prompts != 3 {
		t.Fatalf("%d prompts, %v", *c.prompts, err)
	}
	s.EndAdmin()
	if _, err := s.CheckAdmin(); err != nil || *c.prompts != 4 {
		t.Fatalf("%d prompts, %v", *c.prompts, err)
	}
}

func mustCategories(t *testing.T, s *CleanService) []Category {
	t.Helper()
	list, err := s.Categories()
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestCheckIsForOneDrive(t *testing.T) {
	c := testCore(t, &fakeHost{})
	a := c.old(t, "Temp", "a.tmp")
	s := NewCleanService(c.Core)
	for _, bad := range []string{"", "C", "C:", `C:\Users`, `\\server\share\`, "*"} {
		if p, err := s.Check(bad); err == nil {
			t.Errorf("%q was accepted: %+v", bad, p)
		}
	}
	other := `Q:\`
	p, err := s.Check(other)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Found {
		if f.Files != 0 || len(f.Notes) != 0 || f.Here {
			t.Errorf("found on another drive: %+v", f)
		}
	}
	if r, err := s.Clean(p.Number, []string{"user-temp"}, false); err != nil || r.Freed != 0 || !testutil.Exists(a) {
		t.Fatalf("got %+v, %v", r, err)
	}
}
