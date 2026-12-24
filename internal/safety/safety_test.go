package safety

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/testutil"
	"laytzpc-cleaner/internal/winapi"
)

func everything(string, bool) bool { return true }

// look records an item the way a preview does.
func look(t testing.TB, path string) Item {
	t.Helper()
	var item Item
	folder := filepath.Dir(path)
	err := winapi.ReadDir(folder, make([]byte, winapi.DirBufferSize), func(e *winapi.DirEntry) bool {
		if e.Name == filepath.Base(path) {
			item = NewItem(folder, e)
			return false
		}
		return true
	})
	if err != nil || item.Path == "" {
		t.Fatalf("%s not found: %v", path, err)
	}
	return item
}

func deleter() *Deleter { return &Deleter{Guard: NewGuard(Locations{})} }

func wantSkip(t *testing.T, got Outcome, reason string) {
	t.Helper()
	if got.Done || got.Reason != reason {
		t.Fatalf("got %+v, want it skipped with %q", got, reason)
	}
}

func TestDeletesWhatThePreviewShowed(t *testing.T) {
	base := testutil.Dir(t)
	path := testutil.File(t, 3*testutil.Cluster, base, "a.tmp")
	got := deleter().Delete(look(t, path), Scope{Base: base, Match: everything})
	if !got.Done || got.Freed != 3*testutil.Cluster || testutil.Exists(path) {
		t.Fatalf("got %+v", got)
	}
}

func TestDeletesLongPaths(t *testing.T) {
	base := testutil.Dir(t)
	parts := []string{base}
	for range 6 {
		parts = append(parts, strings.Repeat("long", 13))
	}
	path := testutil.File(t, 10, append(parts, "ファイル.tmp")...)
	if len(path) < 300 {
		t.Fatal("the path is not long enough")
	}
	if got := deleter().Delete(look(t, path), Scope{Base: base, Match: everything}); !got.Done || testutil.Exists(path) {
		t.Fatalf("got %+v", got)
	}
}

// Rule 10.
func TestLockedAndReadOnlyFilesAreSkipped(t *testing.T) {
	base := testutil.Dir(t)
	scope := Scope{Base: base, Match: everything}

	locked := testutil.File(t, 10, base, "locked.tmp")
	item := look(t, locked)
	testutil.Lock(t, locked)
	wantSkip(t, deleter().Delete(item, scope), SkipInUse)

	// A program can allow others to delete a file it has open. It is still in use.
	shared := testutil.File(t, 10, base, "shared.tmp")
	item = look(t, shared)
	name, _ := windows.UTF16PtrFromString(shared)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	wantSkip(t, deleter().Delete(item, scope), SkipInUse)
	windows.CloseHandle(h)

	readOnly := testutil.File(t, 10, base, "readonly.tmp")
	testutil.AddAttributes(t, readOnly, windows.FILE_ATTRIBUTE_READONLY)
	wantSkip(t, deleter().Delete(look(t, readOnly), scope), SkipReadOnly)
	info, err := os.Stat(readOnly)
	if err != nil || info.Mode()&0o200 != 0 {
		t.Fatalf("the file should still be read-only: %v %v", info, err)
	}
	testutil.ClearReadOnly(t, readOnly)
	for _, path := range []string{locked, shared, readOnly} {
		if !testutil.Exists(path) {
			t.Errorf("%s is gone", path)
		}
	}
}

// Rule 6.
func TestChangedFilesAreSkipped(t *testing.T) {
	base := testutil.Dir(t)
	scope := Scope{Base: base, Match: everything}
	path := filepath.Join(base, "a.tmp")

	testutil.File(t, 10, path)
	item := look(t, path)
	testutil.File(t, 11, path)
	wantSkip(t, deleter().Delete(item, scope), SkipChanged)

	item = look(t, path)
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	wantSkip(t, deleter().Delete(item, scope), SkipChanged)

	// Same name, size and date, but a different file.
	item = look(t, path)
	os.Rename(path, path+".old")
	testutil.File(t, 11, path)
	os.Chtimes(path, later, later)
	if again := look(t, path); again.Size != item.Size || again.Modified != item.Modified {
		t.Fatal("the replacement should look the same")
	}
	wantSkip(t, deleter().Delete(item, scope), SkipChanged)

	item = look(t, path)
	os.Remove(path)
	testutil.Folder(t, path)
	wantSkip(t, deleter().Delete(item, scope), SkipChanged)
	os.Remove(path)
	wantSkip(t, deleter().Delete(item, scope), SkipGone)
}

// Rules 5 and 6: a folder is swapped for a junction after every check of the
// path has passed.
func TestFolderSwappedForJunction(t *testing.T) {
	base, outside := testutil.Dir(t), testutil.Dir(t)
	inner := testutil.File(t, 10, base, "sub", "a.tmp")
	precious := testutil.File(t, 10, outside, "a.tmp")
	item := look(t, inner)
	d := deleter()
	d.beforeOpen = func(string) {
		if err := os.Rename(filepath.Join(base, "sub"), filepath.Join(base, "moved")); err != nil {
			t.Fatal(err)
		}
		testutil.Junction(t, outside, filepath.Join(base, "sub"))
	}
	if got := d.Delete(item, Scope{Base: base, Match: everything}); got.Done {
		t.Fatalf("got %+v", got)
	}
	if !testutil.Exists(precious) {
		t.Fatal("a file outside the folder was deleted")
	}

	// Even if the outside file is the very file that was previewed.
	d.beforeOpen = nil
	item = look(t, precious)
	item.Path = filepath.Join(base, "sub", "a.tmp")
	wantSkip(t, d.Delete(item, Scope{Base: base, Match: everything}), SkipMoved)
	if !testutil.Exists(precious) {
		t.Fatal("a file outside the folder was deleted")
	}
}

// Rule 5.
func TestLinksAreSkipped(t *testing.T) {
	base, outside := testutil.Dir(t), testutil.Dir(t)
	precious := testutil.File(t, 10, outside, "a.tmp")
	link := filepath.Join(base, "link")
	testutil.Junction(t, outside, link)
	wantSkip(t, deleter().Delete(look(t, link), Scope{Base: base, Match: everything}), SkipLink)
	if !testutil.Exists(link) || !testutil.Exists(precious) {
		t.Fatal("the link or its target is gone")
	}
}

// Rule 8.
func TestOnlineOnlyFilesAreSkipped(t *testing.T) {
	base := testutil.Dir(t)
	path := testutil.File(t, 10, base, "a.tmp")
	testutil.AddAttributes(t, path, windows.FILE_ATTRIBUTE_OFFLINE)
	wantSkip(t, deleter().Delete(look(t, path), Scope{Base: base, Match: everything}), SkipOnline)
}

func TestFoldersAreRemovedOnlyWhenEmpty(t *testing.T) {
	base := testutil.Dir(t)
	file := testutil.File(t, 10, base, "sub", "a.tmp")
	folder := filepath.Dir(file)
	item, scope := look(t, folder), Scope{Base: base, Match: everything}
	wantSkip(t, deleter().Delete(item, scope), SkipNotEmpty)
	if got := deleter().Delete(look(t, file), scope); !got.Done {
		t.Fatalf("got %+v", got)
	}
	if got := deleter().Delete(item, scope); !got.Done || testutil.Exists(folder) {
		t.Fatalf("got %+v", got)
	}
	wantSkip(t, deleter().Delete(look(t, base), scope), SkipOutside)
	if !testutil.Exists(base) {
		t.Fatal("the base folder is gone")
	}
}

// Rule 1.
func TestOnlyTheRuleScopeIsAllowed(t *testing.T) {
	root := testutil.Dir(t)
	base := testutil.Folder(t, root, "Temp")
	other := testutil.File(t, 10, root, "Temp2", "a.tmp")
	inside := testutil.File(t, 10, base, "a.tmp")
	wantSkip(t, deleter().Delete(look(t, other), Scope{Base: base, Match: everything}), SkipOutside)
	wantSkip(t, deleter().Delete(look(t, inside), Scope{Base: base, Match: func(string, bool) bool { return false }}), SkipOutside)
	wantSkip(t, deleter().Delete(look(t, inside), Scope{}), SkipOutside)
	wantSkip(t, deleter().Delete(look(t, inside), Scope{Base: base}), SkipOutside)

	sneaky := look(t, other)
	sneaky.Path = base + `\..\Temp2\a.tmp`
	wantSkip(t, deleter().Delete(sneaky, Scope{Base: base, Match: everything}), SkipOutside)

	var seen string
	deleter().Delete(look(t, testutil.File(t, 1, base, "x", "Y.tmp")), Scope{Base: base, Match: func(rel string, _ bool) bool { seen = rel; return false }})
	if seen != `x\Y.tmp` {
		t.Fatalf("the rule was asked about %q", seen)
	}
}

func TestHardLinkedFilesFreeNothing(t *testing.T) {
	base := testutil.Dir(t)
	a := testutil.File(t, 3*testutil.Cluster, base, "a.tmp")
	testutil.HardLink(t, a, filepath.Join(base, "b.tmp"))
	if got := deleter().Delete(look(t, a), Scope{Base: base, Match: everything}); !got.Done || got.Freed != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestExcludes(t *testing.T) {
	base := testutil.Dir(t)
	kept := testutil.File(t, 10, base, "Keep Me", "sub", "a.tmp")
	alone := testutil.File(t, 10, base, "alone.tmp")
	other := testutil.File(t, 10, base, "Keep Me Not", "a.tmp")
	d := deleter()
	d.Excludes = NewExcludes([]string{strings.ToLower(filepath.Join(base, "Keep Me")), alone})
	scope := Scope{Base: base, Match: everything}
	for _, path := range []string{kept, alone, filepath.Join(base, "Keep Me")} {
		wantSkip(t, d.Delete(look(t, path), scope), SkipExcluded)
	}
	if got := d.Delete(look(t, other), scope); !got.Done {
		t.Fatalf("got %+v", got)
	}

	// An excluded link protects what it points to.
	link := filepath.Join(testutil.Dir(t), "link")
	testutil.Junction(t, filepath.Dir(kept), link)
	d.Excludes = NewExcludes([]string{link})
	wantSkip(t, d.Delete(look(t, kept), scope), SkipExcluded)
}

func TestOldLogsOnly(t *testing.T) {
	folder := testutil.Dir(t)
	today := time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local)
	for _, name := range []string{"2026-11-01.jsonl", "2026-11-24.jsonl", "2026-12-24.jsonl", "2026-11-01.jsonl.bak", "notes.txt", "x2026-11-01.jsonl"} {
		testutil.File(t, 10, folder, name)
	}
	testutil.Folder(t, folder, "2026-10-01.jsonl")
	if err := DeleteOldLogs(folder, today.AddDate(0, 0, -30)); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(folder)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	want := "2026-10-01.jsonl 2026-11-01.jsonl.bak 2026-11-24.jsonl 2026-12-24.jsonl notes.txt x2026-11-01.jsonl"
	if got := strings.Join(left, " "); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestReplaceOwnFile(t *testing.T) {
	folder := filepath.Join(testutil.Dir(t), "new")
	for _, text := range []string{"first", "second"} {
		if err := ReplaceOwnFile(folder, "settings.json", []byte(text)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(filepath.Join(folder, "settings.json")); string(got) != text {
			t.Fatalf("got %q", got)
		}
	}
	for _, name := range []string{"", `..\x`, `a\b`, "."} {
		if name != "." && ReplaceOwnFile(folder, name, nil) == nil {
			t.Errorf("%q should be refused", name)
		}
	}
}
