package safety

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/testutil"
	"laytzpc-cleaner/internal/winapi"
)

// fakeBin is a folder that stands in for the Recycle Bin.
type fakeBin struct {
	folder string
	do     func(path string) error
	calls  int
}

func (b *fakeBin) Recycle(path string, _ int64) error { b.calls++; return b.do(path) }
func (b *fakeBin) Holds(path string) bool             { return Inside(b.folder, path) }

func newBin(t *testing.T) *fakeBin {
	b := &fakeBin{folder: testutil.Dir(t)}
	b.do = func(path string) error { return os.Rename(path, filepath.Join(b.folder, filepath.Base(path))) }
	return b
}

func lookAt(t *testing.T, d *Deleter, path string) Item {
	t.Helper()
	item, reason := d.Look(path)
	if reason != "" {
		t.Fatalf("%s: %s", path, reason)
	}
	return item
}

func TestRecycle(t *testing.T) {
	folder := testutil.Dir(t)
	path := testutil.File(t, 10, folder, "big.zip")
	d, bin := deleter(), newBin(t)
	got := d.Recycle(lookAt(t, d, path), bin)
	if !got.Done || got.Freed != 0 || testutil.Exists(path) || !testutil.Exists(filepath.Join(bin.folder, "big.zip")) {
		t.Fatalf("got %+v", got)
	}
}

func TestRecycleNeverDeletesInstead(t *testing.T) {
	d := deleter()
	for name, tc := range map[string]struct {
		do     func(string) error
		reason string
		gone   bool
	}{
		"too large":            {func(string) error { return errWouldDelete }, SkipTooLarge, false},
		"no room":              {func(string) error { return errNoRoom }, SkipNoRoom, false},
		"turned off":           {func(string) error { return errBinOff }, SkipBinOff, false},
		"refused":              {func(string) error { return errors.New("no") }, SkipBinFailed, false},
		"silently did nothing": {func(string) error { return nil }, SkipBinFailed, false},
		"deleted it":           {os.Remove, SkipBinUnknown, true},
	} {
		path := testutil.File(t, 10, testutil.Dir(t), "a.zip")
		wantSkip(t, d.Recycle(lookAt(t, d, path), &fakeBin{folder: `C:\nowhere`, do: tc.do}), tc.reason)
		if testutil.Exists(path) == tc.gone {
			t.Errorf("%s: file exists is %v", name, !tc.gone)
		}
	}
}

func TestRecycleChecksTheFileFirst(t *testing.T) {
	folder := testutil.Dir(t)
	d, bin := deleter(), newBin(t)

	changed := testutil.File(t, 10, folder, "changed.zip")
	item := lookAt(t, d, changed)
	testutil.File(t, 20, changed)
	wantSkip(t, d.Recycle(item, bin), SkipChanged)

	locked := testutil.File(t, 10, folder, "locked.zip")
	item = lookAt(t, d, locked)
	testutil.Lock(t, locked)
	wantSkip(t, d.Recycle(item, bin), SkipInUse)

	readOnly := testutil.File(t, 10, folder, "readonly.zip")
	item = lookAt(t, d, readOnly)
	testutil.AddAttributes(t, readOnly, windows.FILE_ATTRIBUTE_READONLY)
	wantSkip(t, d.Recycle(item, bin), SkipReadOnly)
	testutil.ClearReadOnly(t, readOnly)

	excluded := testutil.File(t, 10, folder, "excluded.zip")
	item = lookAt(t, d, excluded)
	d.Excludes = NewExcludes([]string{excluded})
	wantSkip(t, d.Recycle(item, bin), SkipExcluded)
	d.Excludes = nil

	if bin.calls != 0 {
		t.Fatalf("Windows was asked to move %d files that failed a check", bin.calls)
	}
	for name, want := range map[string]string{"disk.vhdx": reasonDisk, "pagefile.sys": fileNames["PAGEFILE.SYS"]} {
		if _, reason := d.Look(testutil.File(t, 1, folder, name)); reason != want {
			t.Errorf("%s: got %q", name, reason)
		}
	}
	online := testutil.File(t, 10, folder, "online.zip")
	testutil.AddAttributes(t, online, windows.FILE_ATTRIBUTE_OFFLINE)
	if _, reason := d.Look(online); reason != SkipOnline {
		t.Errorf("online only: got %q", reason)
	}
	if _, reason := d.Look(testutil.Folder(t, folder, "sub")); reason != SkipNotFile {
		t.Errorf("folder: got %q", reason)
	}
}

// While Windows moves the file by its path, no parent folder can be swapped.
func TestFoldersCannotBeSwappedDuringRecycle(t *testing.T) {
	root := testutil.Dir(t)
	path := testutil.File(t, 10, root, "one", "two", "a.zip")
	d, bin := deleter(), newBin(t)
	move := bin.do
	bin.do = func(path string) error {
		for _, folder := range []string{filepath.Join(root, "one"), filepath.Join(root, "one", "two")} {
			if err := os.Rename(folder, folder+"-moved"); err == nil {
				t.Errorf("%s could be swapped during the move", folder)
			}
		}
		return move(path)
	}
	if got := d.Recycle(lookAt(t, d, path), bin); !got.Done {
		t.Fatalf("got %+v", got)
	}
}

// These use the real Windows code but stop just before anything is moved, so
// the user's Recycle Bin never changes.
func TestShellBinStopsBeforeMoving(t *testing.T) {
	bin := ShellBin{dryRun: true}
	drive := testutil.Dir(t)[:3]
	before, err := bin.Contents(drive)
	if err != nil {
		t.Fatal(err)
	}

	small := testutil.File(t, 10, testutil.Dir(t), "small, & ñ.txt")
	if err := bin.Recycle(small, 10); err != errStopped {
		t.Errorf("small file: got %v", err)
	}
	// Far larger than any Recycle Bin, but it takes up almost no space.
	huge := testutil.SparseFile(t, 8<<40, testutil.Dir(t), "huge.bin")
	if err := bin.Recycle(huge, 8<<40); err != errWouldDelete {
		t.Errorf("huge file: got %v", err)
	}
	if err := bin.Recycle(filepath.Join(filepath.Dir(small), "missing"), 10); err == nil {
		t.Error("a missing file should be an error")
	}
	limits, err := winapi.RecycleBinLimits(drive)
	if err != nil || limits.Off || limits.Capacity <= before.Size {
		t.Fatalf("got limits %+v, %v", limits, err)
	}
	want := errNoRoom
	if before.Size == 0 { // then a file that doesn't fit is also larger than the whole bin
		want = errWouldDelete
	}
	if err := bin.Recycle(small, limits.Capacity-before.Size+1); err != want {
		t.Errorf("no room left: got %v, want %v", err, want)
	}
	if !testutil.Exists(small) || !testutil.Exists(huge) {
		t.Fatal("a file was removed")
	}
	if after, err := bin.Contents(drive); err != nil || after != before {
		t.Errorf("the Recycle Bin changed: %+v, %+v, %v", before, after, err)
	}
}

type pretendBin struct {
	now     BinContents
	emptied bool
}

func (b *pretendBin) Contents(string) (BinContents, error) { return b.now, nil }
func (b *pretendBin) Empty(string) error                   { b.emptied = true; return nil }

// Rule 7.
func TestEmptyBinOnlyIfUnchanged(t *testing.T) {
	shown := BinContents{Drive: `D:\`, Items: 3, Size: 100}
	bin := &pretendBin{now: BinContents{Drive: `D:\`, Items: 4, Size: 120}}
	if got := EmptyBin(bin, shown); got.Done || bin.emptied {
		t.Fatalf("got %+v", got)
	}
	bin.now = shown
	if got := EmptyBin(bin, shown); !got.Done || got.Freed != 100 || !bin.emptied {
		t.Fatalf("got %+v", got)
	}
	// Windows treats an empty drive name as every drive.
	for _, drive := range []string{"", `\\server\share`, `D:\folder`} {
		bin := &pretendBin{now: BinContents{Drive: drive, Items: 1}}
		if EmptyBin(bin, bin.now); bin.emptied {
			t.Errorf("%q should be refused", drive)
		}
	}
}
