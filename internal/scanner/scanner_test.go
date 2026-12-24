package scanner

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/testutil"
	"laytzpc-cleaner/internal/winapi"
)

const c = testutil.Cluster

func scan(t testing.TB, root string) *Result {
	t.Helper()
	r, err := new(Scan).Run(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func paths(t testing.TB, r *Result, q Query) []string {
	t.Helper()
	page, total, _ := r.Files(q, 0, 1<<30)
	if len(page) != total {
		t.Fatalf("got %d files, want %d", len(page), total)
	}
	var list []string
	for _, f := range page {
		p, _ := r.FilePath(f.ID)
		rel, err := filepath.Rel(r.Root, p)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, rel)
	}
	return list
}

func TestTotalsMatchKnownSizes(t *testing.T) {
	root := testutil.Dir(t)
	testutil.File(t, 10*c, root, "a.bin")
	testutil.File(t, 20*c, root, "one", "b.bin")
	testutil.File(t, 30*c, root, "one", "two", "c.bin")
	testutil.Folder(t, root, "empty")

	r := scan(t, root)
	if r.TotalFiles() != 3 || r.TotalFolders() != 4 || r.TotalOnDisk() != 60*c {
		t.Fatalf("got %d files, %d folders, %d bytes", r.TotalFiles(), r.TotalFolders(), r.TotalOnDisk())
	}
	kids, total := r.Subfolders(0, 0, 10)
	if total != 2 || kids[0].Name != "one" || kids[0].SizeOnDisk != 50*c || kids[0].Files != 2 || kids[0].Subfolders != 1 {
		t.Fatalf("unexpected subfolders: %+v", kids)
	}
	if kids[1].Name != "empty" || kids[1].SizeOnDisk != 0 {
		t.Fatalf("unexpected subfolders: %+v", kids)
	}
	if r.Incomplete || len(r.Skipped) != 0 {
		t.Fatalf("scan should be complete: %+v", r.Skipped)
	}
}

func TestHardLinksAreCountedOnce(t *testing.T) {
	root := testutil.Dir(t)
	a := testutil.File(t, 10*c, root, "a.bin")
	testutil.Folder(t, root, "sub")
	testutil.HardLink(t, a, filepath.Join(root, "b.bin"))
	testutil.HardLink(t, a, filepath.Join(root, "sub", "c.bin"))

	r := scan(t, root)
	if r.TotalFiles() != 3 || r.TotalOnDisk() != 10*c {
		t.Fatalf("got %d files, %d bytes", r.TotalFiles(), r.TotalOnDisk())
	}
	files, _, size := r.Files(Query{}, 0, 10)
	repeats := 0
	for _, f := range files {
		if f.RepeatLink {
			repeats++
		}
	}
	if repeats != 2 || size != 10*c {
		t.Fatalf("got %d repeats, %d bytes", repeats, size)
	}
}

func TestSizeOnDiskOfSparseFile(t *testing.T) {
	root := testutil.Dir(t)
	path := testutil.SparseFile(t, 64<<20, root, "sparse.bin")
	r := scan(t, root)
	files, _, _ := r.Files(Query{}, 0, 10)
	want := testutil.SizeOnDisk(t, path)
	if files[0].Size != 64<<20 || files[0].SizeOnDisk != want || want >= 64<<20 {
		t.Fatalf("got size %d, on disk %d, want on disk %d", files[0].Size, files[0].SizeOnDisk, want)
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	root := testutil.Dir(t)
	outside := testutil.Dir(t)
	testutil.File(t, 50*c, outside, "outside.bin")
	testutil.File(t, c, root, "sub", "inside.bin")
	testutil.Junction(t, outside, filepath.Join(root, "junction"))
	testutil.Junction(t, root, filepath.Join(root, "sub", "loop"))

	r := scan(t, root)
	if got := paths(t, r, Query{}); !slices.Equal(got, []string{`sub\inside.bin`}) {
		t.Fatalf("got %v", got)
	}
	if r.TotalOnDisk() != c {
		t.Fatalf("got %d bytes", r.TotalOnDisk())
	}
}

func TestSymlinksAreNotFollowed(t *testing.T) {
	root := testutil.Dir(t)
	outside := testutil.Dir(t)
	file := testutil.File(t, 50*c, outside, "outside.bin")
	testutil.Symlink(t, outside, filepath.Join(root, "folder-link"))
	testutil.Symlink(t, file, filepath.Join(root, "file-link.bin"))
	if r := scan(t, root); r.TotalFiles() != 0 {
		t.Fatalf("got %v", paths(t, r, Query{}))
	}
}

func TestChosenFolderMayBeALink(t *testing.T) {
	real := testutil.Dir(t)
	testutil.File(t, c, real, "a.bin")
	link := filepath.Join(testutil.Dir(t), "link")
	testutil.Junction(t, real, link)
	if r := scan(t, link); r.TotalFiles() != 1 || r.Root != real {
		t.Fatalf("got %d files in %s", r.TotalFiles(), r.Root)
	}
}

func TestOnlineOnlyFilesCountAsZero(t *testing.T) {
	root := testutil.Dir(t)
	path := testutil.File(t, 10*c, root, "cloud.mp4")
	testutil.AddAttributes(t, path, windows.FILE_ATTRIBUTE_OFFLINE)
	testutil.Lock(t, path) // opening its contents would now fail

	r := scan(t, root)
	files, _, _ := r.Files(Query{MinSize: 5 * c}, 0, 10)
	if len(files) != 1 || !files[0].OnlineOnly || files[0].SizeOnDisk != 0 || files[0].Size != 10*c {
		t.Fatalf("got %+v", files)
	}
	if r.TotalOnDisk() != 0 {
		t.Fatalf("got %d bytes", r.TotalOnDisk())
	}
}

func TestUnreadableFolderIsReported(t *testing.T) {
	root := testutil.Dir(t)
	testutil.File(t, c, root, "ok", "a.bin")
	denied := testutil.Folder(t, root, "denied")
	testutil.File(t, c, denied, "secret.bin")
	testutil.DenyListing(t, denied)

	r := scan(t, root)
	if got := paths(t, r, Query{}); !slices.Equal(got, []string{`ok\a.bin`}) {
		t.Fatalf("got %v", got)
	}
	if len(r.Skipped) != 1 || r.Skipped[0].Path != denied || !strings.Contains(r.Skipped[0].Reason, "doesn't allow") {
		t.Fatalf("got %+v", r.Skipped)
	}
	if r.Incomplete {
		t.Fatal("an unreadable folder must not make the scan incomplete")
	}
}

func TestLongAndUnicodePaths(t *testing.T) {
	root := testutil.Dir(t)
	parts := []string{root}
	for range 8 {
		parts = append(parts, strings.Repeat("long-", 10))
	}
	parts = append(parts, "日本語 ñ 🙂", "ファイル,&'% .bin")
	path := testutil.File(t, c, parts...)
	if len(path) < 300 {
		t.Fatal("the path is not long enough")
	}
	r := scan(t, root)
	files, _, _ := r.Files(Query{}, 0, 10)
	if len(files) != 1 {
		t.Fatalf("got %d files, skipped %+v", len(files), r.Skipped)
	}
	if got, _ := r.FilePath(files[0].ID); got != path {
		t.Fatalf("got  %s\nwant %s", got, path)
	}
}

func TestCancelKeepsPartialResults(t *testing.T) {
	root := testutil.Dir(t)
	for i := range 60 {
		for j := range 20 {
			testutil.File(t, 1, root, fmt.Sprint(i), fmt.Sprint(j))
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	r, err := new(Scan).Run(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Incomplete || time.Since(started) > time.Second {
		t.Fatalf("incomplete=%v after %v", r.Incomplete, time.Since(started))
	}
	if r.TotalFiles() >= 1200 {
		t.Fatal("the scan did not stop early")
	}
}

func TestNetworkAndMissingFoldersAreRefused(t *testing.T) {
	for _, path := range []string{`\\server\share`, `\\?\UNC\server\share`, `//server/share`} {
		if _, err := ResolveRoot(path); err != ErrNetworkDrive {
			t.Errorf("%s: got %v", path, err)
		}
	}
	root := testutil.Dir(t)
	if _, err := ResolveRoot(filepath.Join(root, "missing")); err == nil {
		t.Error("a missing folder should be refused")
	}
	if _, err := ResolveRoot(testutil.File(t, 1, root, "file")); err != ErrNotFolder {
		t.Errorf("got %v for a file", err)
	}
	if _, err := ResolveRoot("relative"); err == nil {
		t.Error("a relative path should be refused")
	}
}

func queryResult(now time.Time) *Result {
	ago := func(days int) int64 {
		return now.AddDate(0, 0, -days).UnixMicro()*10 + 116444736000000000
	}
	r := &Result{Root: `C:\x`, dirs: []dirRec{{name: `C:\x`, parent: -1}, {name: "b", parent: 0}, {name: "a", parent: 0}}}
	r.files = []fileRec{
		{name: "Movie.MP4", disk: 500 << 20, size: 500 << 20, modified: ago(400), dir: 1},
		{name: "backup.zip", disk: 300 << 20, size: 300 << 20, modified: ago(10), dir: 2},
		{name: "movie notes.txt", disk: 1 << 20, size: 1 << 20, modified: ago(100), dir: 0},
		{name: "clip.mov", disk: 100 << 20, size: 100 << 20, modified: ago(1), dir: 1},
	}
	r.finish()
	return r
}

func TestFilters(t *testing.T) {
	r := queryResult(time.Now())
	for _, tc := range []struct {
		name string
		q    Query
		want string
	}{
		{"everything", Query{}, "Movie.MP4 backup.zip clip.mov movie notes.txt"},
		{"minimum size", Query{MinSize: 100 << 20}, "Movie.MP4 backup.zip clip.mov"},
		{"kind", Query{Kind: KindVideo}, "Movie.MP4 clip.mov"},
		{"age", Query{OlderThanDays: 30}, "Movie.MP4 movie notes.txt"},
		{"search", Query{Search: " MOVIE "}, "Movie.MP4 movie notes.txt"},
		{"combined", Query{MinSize: 100 << 20, Kind: KindVideo, OlderThanDays: 30, Search: "mov"}, "Movie.MP4"},
		{"smallest first", Query{Ascending: true}, "movie notes.txt clip.mov backup.zip Movie.MP4"},
		{"by name", Query{Sort: SortName, Ascending: true}, "backup.zip clip.mov movie notes.txt Movie.MP4"},
		{"newest first", Query{Sort: SortModified}, "clip.mov backup.zip movie notes.txt Movie.MP4"},
		{"by folder", Query{Sort: SortPath, Ascending: true}, "movie notes.txt backup.zip clip.mov Movie.MP4"},
		{"no match", Query{Search: "nothing"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, _, _ := r.Files(tc.q, 0, 100)
			var names []string
			for _, f := range page {
				names = append(names, f.Name)
			}
			if got := strings.Join(names, " "); got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestPaging(t *testing.T) {
	r := queryResult(time.Now())
	page, total, _ := r.Files(Query{}, 1, 2)
	if total != 4 || len(page) != 2 || page[0].Name != "backup.zip" {
		t.Fatalf("got %d of %d: %+v", len(page), total, page)
	}
	if page, _, _ := r.Files(Query{}, 99, 2); len(page) != 0 {
		t.Fatal("a page past the end should be empty")
	}
	if _, ok := r.FilePath(99); ok {
		t.Fatal("an unknown file ID should be refused")
	}
	if _, ok := r.DirPath(-1); ok {
		t.Fatal("an unknown folder ID should be refused")
	}
}

func TestLinkAndCloudDetection(t *testing.T) {
	entry := winapi.DirEntry{Attributes: windows.FILE_ATTRIBUTE_REPARSE_POINT, ReparseTag: 0x9000301A}
	if entry.IsLink() || !entry.IsCloud() {
		t.Error("OneDrive items are cloud files, not links")
	}
	for name, tag := range map[string]uint32{"junction": windows.IO_REPARSE_TAG_MOUNT_POINT, "symlink": windows.IO_REPARSE_TAG_SYMLINK} {
		entry.ReparseTag = tag
		if !entry.IsLink() || entry.IsCloud() {
			t.Errorf("a %s is a link", name)
		}
	}
	for _, attr := range []uint32{0x1000, 0x40000, 0x400000} {
		if e := (winapi.DirEntry{Attributes: attr}); !e.IsOnlineOnly() {
			t.Errorf("attribute %#x means online only", attr)
		}
	}
}
