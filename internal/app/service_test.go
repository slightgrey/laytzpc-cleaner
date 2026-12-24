package app

import (
	"strings"
	"testing"
	"time"

	"laytzpc-cleaner/internal/testutil"
)

type fakeHost struct {
	finished chan ScanFinished
	copied   string
	answer   string // what the user picks in a file or folder window
	quit     bool
}

func (h *fakeHost) Emit(event string, data any) {
	if f, ok := data.(ScanFinished); ok && event == EventScanFinished {
		h.finished <- f
	}
}
func (h *fakeHost) ChooseFolder(string) (string, error) { return h.answer, nil }
func (h *fakeHost) ChooseFile(string) (string, error)   { return h.answer, nil }
func (h *fakeHost) CopyText(text string) bool           { h.copied = text; return true }
func (h *fakeHost) Quit()                               { h.quit = true }

func scanNow(t *testing.T, s *ScanService, h *fakeHost, root string) *ScanSummary {
	t.Helper()
	number, err := s.StartScan(root)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case f := <-h.finished:
		if f.Error != "" || f.Scan != number {
			t.Fatalf("got %+v", f)
		}
		return f.Summary
	case <-time.After(20 * time.Second):
		t.Fatal("the scan did not finish")
		return nil
	}
}

func TestScanThroughTheService(t *testing.T) {
	root := testutil.Dir(t)
	big := testutil.File(t, 4*testutil.Cluster, root, "sub", "big, & 'odd'.mp4")
	testutil.File(t, 1, root, "small.txt")
	h := &fakeHost{finished: make(chan ScanFinished, 1)}
	s := NewScanService(testCore(t, h).Core)
	sum := scanNow(t, s, h, root)
	if sum.Files != 2 || sum.Folders != 2 || sum.Incomplete {
		t.Fatalf("got %+v", sum)
	}
	page, err := s.Files(sum.Scan, FileQuery{MinSize: testutil.Cluster}, 0, 100)
	if err != nil || page.Total != 1 || page.Rows[0].Kind != "video" || page.Rows[0].Modified == 0 {
		t.Fatalf("got %+v, %v", page, err)
	}
	if err := s.CopyPath(Item{Scan: sum.Scan, ID: page.Rows[0].ID}); err != nil || h.copied != big {
		t.Fatalf("copied %q, %v", h.copied, err)
	}
	folders, err := s.Subfolders(sum.Scan, 0, 0, 100)
	if err != nil || folders.Total != 1 || folders.Rows[0].Name != "sub" {
		t.Fatalf("got %+v, %v", folders, err)
	}

	// IDs from an earlier scan must never point at files in a newer one.
	old := Item{Scan: sum.Scan, ID: page.Rows[0].ID}
	scanNow(t, s, h, root)
	if err := s.CopyPath(old); err != errOldScan {
		t.Fatalf("got %v", err)
	}
	if _, err := s.Files(old.Scan, FileQuery{}, 0, 100); err != errOldScan {
		t.Fatalf("got %v", err)
	}
}

func TestPagesAreLimited(t *testing.T) {
	root := testutil.Dir(t)
	for i := range maxPage + 5 {
		testutil.File(t, 0, root, strings.Repeat("x", 1+i/26)+string(rune('a'+i%26)))
	}
	h := &fakeHost{finished: make(chan ScanFinished, 1)}
	s := NewScanService(testCore(t, h).Core)
	sum := scanNow(t, s, h, root)
	page, err := s.Files(sum.Scan, FileQuery{}, 0, 1<<30)
	if err != nil || len(page.Rows) != maxPage || page.Total != maxPage+5 {
		t.Fatalf("got %d of %d, %v", len(page.Rows), page.Total, err)
	}
}

func TestErrorsSayWhatToDo(t *testing.T) {
	s := NewScanService(testCore(t, &fakeHost{}).Core)
	for path, want := range map[string]string{`\\server\share`: "Network drives", `C:\no-such-folder-here`: "isn't there"} {
		if _, err := s.StartScan(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", path, err)
		}
	}
}

func TestEachDriveKeepsItsScan(t *testing.T) {
	root := testutil.Dir(t)
	testutil.File(t, 1, root, "a.txt")
	h := &fakeHost{finished: make(chan ScanFinished, 1)}
	s := NewScanService(testCore(t, h).Core)
	first := scanNow(t, s, h, root)
	// Tests have no second drive, so this one is made up.
	r, err := s.resultOf(first.Scan)
	if err != nil {
		t.Fatal(err)
	}
	s.results[`Q:\`] = scanned{99, r}
	second := scanNow(t, s, h, root)
	if _, err := s.Files(99, FileQuery{}, 0, 10); err != nil {
		t.Errorf("scanning one drive dropped another: %v", err)
	}
	if _, err := s.Files(second.Scan, FileQuery{}, 0, 10); err != nil {
		t.Error(err)
	}
	if _, err := s.Files(first.Scan, FileQuery{}, 0, 10); err != errOldScan {
		t.Errorf("got %v", err)
	}
	if len(s.results) != 2 {
		t.Errorf("got %d results", len(s.results))
	}
}
