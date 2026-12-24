package safety

import (
	"path/filepath"
	"testing"

	"laytzpc-cleaner/internal/testutil"
)

func TestDeleteOwnData(t *testing.T) {
	home, outside := testutil.Dir(t), testutil.Dir(t)
	data := filepath.Join(home, "LaytzPC Cleaner")
	precious := testutil.File(t, 10, outside, "precious.txt")
	neighbour := testutil.File(t, 10, home, "LaytzPC Cleaner 2", "settings.json")
	fill := func() {
		testutil.File(t, 10, data, "settings.json")
		testutil.File(t, 10, data, "logs", "2026-12-24.jsonl")
		testutil.File(t, 10, data, "WebView2", "EBWebView", "Default", "Cache", "data_0")
		testutil.File(t, 10, data, DownloadFolder, "setup.exe")
	}
	fill()
	testutil.Junction(t, outside, filepath.Join(data, "WebView2", "link"))

	DeleteDownload(data)
	if testutil.Exists(filepath.Join(data, DownloadFolder)) || !testutil.Exists(filepath.Join(data, "settings.json")) {
		t.Fatal("only the downloaded update should be gone")
	}
	if left, err := DeleteOwnData(data); err != nil || left != 0 || testutil.Exists(data) {
		t.Fatalf("%d left, %v", left, err)
	}
	if left, err := DeleteOwnData(data); err != nil || left != 0 {
		t.Fatalf("nothing to do should be fine: %d left, %v", left, err)
	}

	// Files that aren't the app's own stay, and so does the folder.
	fill()
	other := testutil.File(t, 10, data, "my notes.txt")
	if left, err := DeleteOwnData(data); err != nil || left != 0 || testutil.Exists(filepath.Join(data, "logs")) {
		t.Fatalf("%d left, %v", left, err)
	}
	// So do files in use.
	locked := testutil.File(t, 10, data, "logs", "2026-12-24.jsonl")
	testutil.Lock(t, locked)
	if left, err := DeleteOwnData(data); err != nil || left != 2 { // the file and its folder
		t.Fatalf("%d left, %v", left, err)
	}
	for _, path := range []string{precious, neighbour, other, locked} {
		if !testutil.Exists(path) {
			t.Errorf("%s is gone", path)
		}
	}
}

func TestDeleteOwnDataRefusesALink(t *testing.T) {
	home, outside := testutil.Dir(t), testutil.Dir(t)
	precious := testutil.File(t, 10, outside, "logs", "2026-12-24.jsonl")
	link := filepath.Join(home, "LaytzPC Cleaner")
	testutil.Junction(t, outside, link)
	if _, err := DeleteOwnData(link); err == nil {
		t.Error("a link to another place should be refused")
	}
	if !testutil.Exists(precious) {
		t.Error("a file outside is gone")
	}
}
