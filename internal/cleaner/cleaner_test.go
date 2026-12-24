package cleaner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/rules"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/testutil"
	builtin "laytzpc-cleaner/rules"
)

const cl = testutil.Cluster

// pc is a pretend user profile inside a temporary folder.
type pc struct {
	*Engine
	local, temp, logs string
	env               map[string]string
	excludes          []string
	settingsErr       error
	running           map[string]bool
	bin               *bin
}

type bin struct {
	contents map[string]safety.BinContents
	emptied  []string
}

func (b *bin) Contents(drive string) (safety.BinContents, error) { return b.contents[drive], nil }
func (b *bin) Empty(drive string) error                          { b.emptied = append(b.emptied, drive); return nil }

func newPC(t *testing.T) *pc {
	t.Helper()
	home := testutil.Dir(t)
	p := &pc{local: testutil.Folder(t, home, "AppData", "Local"), running: map[string]bool{}}
	p.temp = testutil.Folder(t, p.local, "Temp")
	p.logs = filepath.Join(p.local, "LaytzPC Cleaner", "logs")
	p.env = map[string]string{"TEMP": p.temp, "LOCALAPPDATA": p.local}
	p.bin = &bin{contents: map[string]safety.BinContents{`X:\`: {Drive: `X:\`, Items: 2, Size: 500}, `Y:\`: {Drive: `Y:\`}}}
	all, problems := rules.Load(builtin.Files)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	p.Engine = &Engine{
		Rules: slices.DeleteFunc(all, func(r rules.Rule) bool { return r.RequiresAdmin }),
		Guard: safety.NewGuard(safety.Locations{
			FolderOnly: []string{home, p.local}, TempFolder: p.temp, AppData: filepath.Dir(p.logs),
			ChromiumData:  []string{filepath.Join(p.local, `Google\Chrome\User Data`), filepath.Join(p.local, `Microsoft\Edge\User Data`)},
			FirefoxCaches: []string{filepath.Join(p.local, `Mozilla\Firefox\Profiles`)},
		}),
		Excludes: func() ([]string, error) { return p.excludes, p.settingsErr },
		Getenv:   func(name string) string { return p.env[name] },
		Running:  func() (map[string]bool, error) { return p.running, nil },
		Bin:      p.bin, Drives: func() []string { return []string{`X:\`, `Y:\`} },
		Log: logger.New(p.logs),
	}
	return p
}

// old creates a file that is old enough to clean.
func (p *pc) old(t *testing.T, size int, parts ...string) string {
	t.Helper()
	path := testutil.File(t, size, append([]string{p.local}, parts...)...)
	testutil.Age(t, path, 100, 100)
	return path
}

func (p *pc) scan(t *testing.T, ids ...string) *Preview {
	t.Helper()
	preview, err := p.Scan(context.Background(), ids, new(Progress))
	if err != nil {
		t.Fatal(err)
	}
	return preview
}

func (p *pc) clean(t *testing.T, preview *Preview, ids ...string) *Results {
	t.Helper()
	c, err := preview.Confirm(ids)
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Clean(context.Background(), c, new(Progress))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (p *pc) log(t *testing.T) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(p.logs, "*.jsonl"))
	var all []byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, data...)
	}
	return string(all)
}

func gone(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if testutil.Exists(p) {
			t.Errorf("%s should be gone", p)
		}
	}
}

func kept(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if !testutil.Exists(p) {
			t.Errorf("%s should still be there", p)
		}
	}
}

func TestTemporaryFiles(t *testing.T) {
	p := newPC(t)
	a := p.old(t, 3*cl, "Temp", "a.tmp")
	b := p.old(t, 2*cl, "Temp", "sub", "deep", "b.tmp")
	for _, folder := range []string{filepath.Dir(b), filepath.Dir(filepath.Dir(b))} {
		testutil.Age(t, folder, 100, 100)
	}
	recent := testutil.File(t, cl, p.temp, "recent.tmp")
	unpacked := testutil.File(t, cl, p.temp, "unpacked.tmp") // created now, with an old date from its archive
	testutil.Age(t, unpacked, 0, 5000)
	mixedOld := p.old(t, cl, "Temp", "mixed", "old.tmp")
	mixedNew := testutil.File(t, cl, p.temp, "mixed", "new.tmp")
	readOnly := p.old(t, cl, "Temp", "readonly.tmp")
	testutil.AddAttributes(t, readOnly, windows.FILE_ATTRIBUTE_READONLY)
	defer testutil.ClearReadOnly(t, readOnly)
	outside := p.old(t, cl, "Temp2", "c.tmp")

	preview := p.scan(t, "user-temp")
	found := preview.Found[0]
	if found.Files != 3 || found.Size != 6*cl || len(found.Notes) != 0 {
		t.Fatalf("found %d files, %d bytes, notes %v", found.Files, found.Size, found.Notes)
	}
	var listed []string
	for _, f := range found.List(0, 100) {
		listed = append(listed, f.Path)
	}
	slices.Sort(listed)
	want := []string{a, mixedOld, b}
	slices.Sort(want)
	if !slices.Equal(listed, want) {
		t.Fatalf("got  %v\nwant %v", listed, want)
	}
	kept(t, a, b, mixedOld) // a preview changes nothing

	r := p.clean(t, preview, "user-temp")
	if r.Freed() != 6*cl || r.Reports[0].Removed != 3 || len(r.Reports[0].Skipped) != 0 || r.Problem != "" {
		t.Fatalf("got %+v", r.Reports[0])
	}
	gone(t, a, b, mixedOld, filepath.Join(p.temp, "sub"))
	kept(t, recent, unpacked, mixedNew, readOnly, outside, p.temp)
	log := p.log(t)
	for _, text := range []string{`"result":"started"`, `a.tmp","size":12288,"items":1,"freed":12288,"result":"deleted"`, `b.tmp`, `"result":"finished"`} {
		if !strings.Contains(log, text) {
			t.Errorf("the log should contain %s:\n%s", text, log)
		}
	}
}

// Rule 7.
func TestOnlyThePreviewIsDeleted(t *testing.T) {
	p := newPC(t)
	p.old(t, cl, "Temp", "sub", "a.tmp")
	testutil.Age(t, filepath.Join(p.temp, "sub"), 100, 100)
	preview := p.scan(t, "user-temp")
	late := p.old(t, cl, "Temp", "sub", "late.tmp")
	r := p.clean(t, preview, "user-temp")
	kept(t, late)
	if r.Reports[0].Removed != 1 || len(r.Reports[0].Skipped) != 0 {
		t.Fatalf("got %+v", r.Reports[0])
	}
}

// Rule 7.
func TestCleaningNeedsAConfirmedPreview(t *testing.T) {
	p := newPC(t)
	a := p.old(t, cl, "Temp", "a.tmp")
	ctx := context.Background()
	for name, c := range map[string]*Confirmed{"nothing": nil, "made up": {}, "made up IDs": {ids: []string{"user-temp"}}} {
		if _, err := p.Clean(ctx, c, new(Progress)); !errors.Is(err, ErrNotConfirmed) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	preview := p.scan(t, "user-temp")
	if _, err := preview.Confirm(nil); err == nil {
		t.Error("confirming nothing should fail")
	}
	if _, err := preview.Confirm([]string{"browser-caches"}); !errors.Is(err, ErrUnknownCategory) {
		t.Errorf("a category that wasn't shown: got %v", err)
	}
	other := newPC(t)
	c, err := preview.Confirm([]string{"user-temp"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Clean(ctx, c, new(Progress)); !errors.Is(err, ErrNotConfirmed) {
		t.Errorf("another engine's preview: got %v", err)
	}
	kept(t, a)
	if _, err := p.Clean(ctx, c, new(Progress)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Clean(ctx, c, new(Progress)); !errors.Is(err, ErrAlreadyUsed) {
		t.Errorf("used twice: got %v", err)
	}
	if _, err := preview.Confirm([]string{"user-temp"}); !errors.Is(err, ErrAlreadyUsed) {
		t.Errorf("confirmed twice: got %v", err)
	}
	if _, err := p.Scan(ctx, []string{"no-such-category"}, new(Progress)); !errors.Is(err, ErrUnknownCategory) {
		t.Errorf("unknown category: got %v", err)
	}
}

func TestLockedFilesAreReported(t *testing.T) {
	p := newPC(t)
	locked := p.old(t, cl, "Temp", "locked.tmp")
	free := p.old(t, cl, "Temp", "free.tmp")
	testutil.Lock(t, locked)
	r := p.clean(t, p.scan(t, "user-temp"), "user-temp").Reports[0]
	if r.Removed != 1 || len(r.Skipped) != 1 || r.Skipped[0] != (Skipped{locked, safety.SkipInUse}) {
		t.Fatalf("got %+v", r)
	}
	gone(t, free)
	kept(t, locked)
	if !strings.Contains(p.log(t), `"result":"skipped","reason":"Another program is using it."`) {
		t.Error("skipped files should be in the log")
	}
}

func TestBrowserCaches(t *testing.T) {
	p := newPC(t)
	const chrome, firefox = `Google\Chrome\User Data`, `Mozilla\Firefox\Profiles\ab.default`
	caches := []string{
		p.old(t, cl, chrome, "Default", "Cache", "Cache_Data", "f_1"),
		p.old(t, cl, chrome, "Profile 3", "Code Cache", "js", "x"),
		p.old(t, cl, chrome, "Default", "GPUCache", "data_1"),
		p.old(t, cl, firefox, "cache2", "entries", "x"),
		p.old(t, cl, firefox, "startupCache", "x"),
	}
	private := []string{
		p.old(t, cl, chrome, "Local State"),
		p.old(t, cl, chrome, "Default", "Network", "Cookies"),
		p.old(t, cl, chrome, "Default", "History"),
		p.old(t, cl, chrome, "Default", "Login Data"),
		p.old(t, cl, chrome, "Default", "Sessions", "Tabs_1"),
		p.old(t, cl, chrome, "Default", "Service Worker", "CacheStorage", "x"),
		p.old(t, cl, chrome, "Default", "IndexedDB", "x"),
		p.old(t, cl, chrome, "Default", "Local Storage", "x"),
		p.old(t, cl, chrome, "Default", "Extensions", "Cache", "x"),
		p.old(t, cl, firefox, "storage", "x"),
	}
	edge := p.old(t, cl, `Microsoft\Edge\User Data`, "Default", "Cache", "x")
	p.running["msedge.exe"] = true

	preview := p.scan(t, "browser-caches")
	found := preview.Found[0]
	if found.Files != int64(len(caches)) || len(found.Notes) != 1 || !strings.Contains(found.Notes[0], "Startup boost") {
		t.Fatalf("found %d files, notes %v", found.Files, found.Notes)
	}
	// Chrome is opened between the preview and the cleanup.
	p.running["chrome.exe"] = true
	r := p.clean(t, preview, "browser-caches").Reports[0]
	if r.Removed != 2 || len(r.Skipped) == 0 || !strings.Contains(r.Skipped[0].Reason, "Google Chrome is open") {
		t.Fatalf("got %+v", r)
	}
	kept(t, caches[:3]...)
	gone(t, caches[3:]...)

	delete(p.running, "chrome.exe")
	p.clean(t, p.scan(t, "browser-caches"), "browser-caches")
	gone(t, caches...)
	kept(t, private...)
	kept(t, edge, filepath.Join(p.local, chrome, "Default", "Cache"))
}

func TestOtherCategories(t *testing.T) {
	p := newPC(t)
	remove := []string{
		testutil.File(t, cl, p.local, `Microsoft\Windows\Explorer`, "thumbcache_256.db"),
		testutil.File(t, cl, p.local, "D3DSCache", "abc", "x.val"),
		testutil.File(t, cl, p.local, "CrashDumps", "app.exe.123.dmp"),
		testutil.File(t, cl, p.local, `Microsoft\Windows\WER\ReportArchive\x`, "Report.wer"),
	}
	keep := []string{
		testutil.File(t, cl, p.local, `Microsoft\Windows\Explorer`, "iconcache_256.db"),
		testutil.File(t, cl, p.local, `Microsoft\Windows\WER`, "other.txt"),
		testutil.File(t, cl, p.local, `Microsoft\Windows`, "UsrClass.dat"),
	}
	r := p.clean(t, p.scan(t, "display-caches", "crash-reports"), "display-caches", "crash-reports")
	if r.Freed() != 4*cl {
		t.Fatalf("freed %d", r.Freed())
	}
	gone(t, remove...)
	kept(t, keep...)
}

func TestExcludedFilesAreNotEvenShown(t *testing.T) {
	p := newPC(t)
	keep := p.old(t, cl, "Temp", "mine", "a.tmp")
	p.old(t, cl, "Temp", "b.tmp")
	p.excludes = []string{filepath.Dir(keep)}
	preview := p.scan(t, "user-temp")
	if preview.Found[0].Files != 1 {
		t.Fatalf("found %d files", preview.Found[0].Files)
	}
	p.clean(t, preview, "user-temp")
	kept(t, keep)

	// Excluded after the preview.
	late := p.old(t, cl, "Temp", "late.tmp")
	p.excludes = nil
	preview = p.scan(t, "user-temp")
	p.excludes = []string{late}
	p.clean(t, preview, "user-temp")
	kept(t, late)
}

// Rule 9.
func TestNothingRunsWhenSomethingIsUnclear(t *testing.T) {
	p := newPC(t)
	a := p.old(t, cl, "Temp", "a.tmp")
	project := p.old(t, cl, "Projects", "shop", "index.php")
	for name, temp := range map[string]string{
		"missing": "", "drive": `C:\`, "profile": filepath.Dir(filepath.Dir(p.local)), "project": filepath.Dir(project), "app data": p.local,
	} {
		p.env["TEMP"] = temp
		found := p.scan(t, "user-temp").Found[0]
		if found.Files != 0 || len(found.Notes) != 1 {
			t.Errorf("%s: found %d files, notes %v", name, found.Files, found.Notes)
		}
	}
	p.env["TEMP"] = p.temp

	preview := p.scan(t, "user-temp")
	c, err := preview.Confirm([]string{"user-temp"})
	if err != nil {
		t.Fatal(err)
	}
	p.settingsErr = errors.New("damaged")
	if _, err := p.Clean(context.Background(), c, new(Progress)); err == nil {
		t.Error("cleaning must stop when the exclude list can't be read")
	}
	if _, err := p.Scan(context.Background(), []string{"user-temp"}, new(Progress)); err == nil {
		t.Error("scanning must stop when the exclude list can't be read")
	}
	if !strings.Contains(p.log(t), `"result":"note"`) {
		t.Error("folders that were left out should be in the log")
	}
	kept(t, a, project)

	// The log can't be written, because a file is where its folder should be.
	p = newPC(t)
	a = p.old(t, cl, "Temp", "a.tmp")
	testutil.File(t, 1, p.logs)
	c, err = p.scan(t, "user-temp").Confirm([]string{"user-temp"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Clean(context.Background(), c, new(Progress)); err == nil {
		t.Error("cleaning must stop when the log can't be written")
	}
	kept(t, a)
}

func TestCancel(t *testing.T) {
	p := newPC(t)
	for i := range 20 {
		p.old(t, cl, "Temp", string(rune('a'+i))+".tmp")
	}
	c, err := p.scan(t, "user-temp").Confirm([]string{"user-temp"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	progress := new(Progress)
	go func() {
		for progress.Items.Load() < 1 {
		}
		cancel()
	}()
	r, err := p.Clean(ctx, c, progress)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(p.temp)
	if removed := r.Reports[0].Removed; removed+int64(len(left)) != 20 || removed == 0 {
		t.Fatalf("removed %d, left %d", removed, len(left))
	}
	if r.Cancelled != (len(left) > 0) {
		t.Fatalf("cancelled is %v with %d files left", r.Cancelled, len(left))
	}
	if r.Cancelled && !strings.Contains(p.log(t), `"result":"cancelled"`) {
		t.Error("the log should say that the cleanup was cancelled")
	}
}

func TestRecycleBinCategory(t *testing.T) {
	p := newPC(t)
	preview := p.scan(t, RecycleBin)
	f := preview.Found[0]
	if len(f.Bins) != 1 || f.Files != 2 || f.Size != 500 || f.Category.DefaultEnabled || f.Category.Risk != rules.Review {
		t.Fatalf("got %+v", f)
	}
	p.bin.contents[`X:\`] = safety.BinContents{Drive: `X:\`, Items: 3, Size: 600}
	if r := p.clean(t, preview, RecycleBin); r.Freed() != 0 || len(p.bin.emptied) != 0 || len(r.Reports[0].Skipped) != 1 {
		t.Fatalf("got %+v, emptied %v", r.Reports[0], p.bin.emptied)
	}
	if r := p.clean(t, p.scan(t, RecycleBin), RecycleBin); r.Freed() != 600 || !slices.Equal(p.bin.emptied, []string{`X:\`}) {
		t.Fatalf("got %+v, emptied %v", r.Reports[0], p.bin.emptied)
	}
}

func TestCategoriesAreTheApprovedOnes(t *testing.T) {
	want := map[string]bool{"user-temp": true, "display-caches": true, "crash-reports": true, "browser-caches": false, RecycleBin: false}
	got := newPC(t).Categories()
	if len(got) != len(want) {
		t.Errorf("got %d categories", len(got))
	}
	for _, c := range got {
		if on, ok := want[c.ID]; !ok || c.DefaultEnabled != on || c.RequiresAdmin || c.Description == "" {
			t.Errorf("unexpected category %+v", c)
		}
	}
}

func TestOneDrive(t *testing.T) {
	p := newPC(t)
	a := p.old(t, cl, "Temp", "a.tmp")
	p.old(t, cl, "Google", "Chrome", "User Data", "Default", "Cache", "f_1")
	p.running["chrome.exe"] = true
	here := strings.ToUpper(a[:3])
	p.bin.contents[`Y:\`] = safety.BinContents{Drive: `Y:\`, Items: 9, Size: 900}
	scan := func(drive string) map[string]*Found {
		preview, err := p.ScanDrive(context.Background(), []string{"user-temp", "browser-caches", RecycleBin}, drive, new(Progress))
		if err != nil {
			t.Fatal(err)
		}
		return map[string]*Found{"temp": preview.Found[0], "browser": preview.Found[1], "bin": preview.Found[2]}
	}
	f := scan(strings.ToLower(here))
	if f["temp"].Files != 1 || !f["temp"].Here || len(f["browser"].Notes) != 1 || !f["browser"].Here || f["bin"].Files != 0 || f["bin"].Here {
		t.Errorf("this drive: got %+v, %+v, %+v", f["temp"], f["browser"], f["bin"])
	}
	f = scan(`Y:\`)
	if f["temp"].Files != 0 || f["temp"].Here || len(f["browser"].Notes) != 0 || f["browser"].Here {
		t.Errorf("another drive: got %+v, %+v", f["temp"], f["browser"])
	}
	if b := f["bin"]; b.Files != 9 || len(b.Bins) != 1 || b.Bins[0].Drive != `Y:\` || !b.Here {
		t.Errorf("another drive's bin: got %+v", b)
	}
}
