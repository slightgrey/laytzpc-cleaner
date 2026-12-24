package winapi_test

import (
	"path/filepath"
	"testing"

	"laytzpc-cleaner/internal/testutil"
	"laytzpc-cleaner/internal/winapi"
)

func TestBothListingsAgree(t *testing.T) {
	root := testutil.Dir(t)
	testutil.File(t, 3*testutil.Cluster, root, "file.bin")
	testutil.Folder(t, root, "folder")
	testutil.Junction(t, root, filepath.Join(root, "junction"))

	list := func(simple bool) map[string]winapi.DirEntry {
		entries := map[string]winapi.DirEntry{}
		err := winapi.ReadDirForTest(root, simple, func(e *winapi.DirEntry) bool {
			entry := *e
			if simple == entry.HasFileID {
				t.Errorf("%s: HasFileID is %v", entry.Name, entry.HasFileID)
			}
			entry.FileID, entry.HasFileID = [16]byte{}, false
			entries[entry.Name] = entry
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		return entries
	}
	full, simple := list(false), list(true)
	if len(full) != 3 || len(simple) != 3 {
		t.Fatalf("got %d and %d entries, want 3", len(full), len(simple))
	}
	for name, want := range full {
		if simple[name] != want {
			t.Errorf("%s:\nfull   %+v\nsimple %+v", name, want, simple[name])
		}
	}
	junction := full["junction"]
	if !junction.IsLink() {
		t.Error("the junction should be a link")
	}
}

func TestManyEntriesNeedSeveralReads(t *testing.T) {
	root := testutil.Dir(t)
	for i := range 700 {
		testutil.File(t, 0, root, filepath.Base(t.Name())+"-with-a-rather-long-file-name-"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	names := map[string]bool{}
	if err := winapi.ReadDir(root, make([]byte, 4096), func(e *winapi.DirEntry) bool {
		names[e.Name] = true
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if len(names) != 700 {
		t.Fatalf("got %d names, want 700", len(names))
	}
}
