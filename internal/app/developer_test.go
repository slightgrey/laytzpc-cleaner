package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laytzpc-cleaner/internal/developer"
	"laytzpc-cleaner/internal/testutil"
)

func developerCore(t *testing.T) (*core, *fakeHost, *DeveloperService, *CleanService, *RecycleService) {
	h := &fakeHost{}
	c := testCore(t, h)
	clean := NewCleanService(c.Core)
	recycle := NewRecycleService(c.Core, NewScanService(c.Core))
	return c, h, NewDeveloperService(c.Core, clean, recycle), clean, recycle
}

func TestProjectFolders(t *testing.T) {
	c, h, s, _, _ := developerCore(t)
	work := testutil.Folder(t, c.home, "work")
	for _, bad := range []string{`C:\`, `C:\Program Files`, os.Getenv("SystemRoot"), testutil.Folder(t, c.home, ".vscode", "extensions")} {
		h.answer = bad
		if list, err := s.Pick(); err == nil {
			t.Errorf("%s was accepted: %+v", bad, list)
		}
	}
	h.answer = work
	for range 2 {
		if list, err := s.Pick(); err != nil || len(list) != 1 || list[0].Path != work || list[0].Problem != "" {
			t.Fatalf("got %+v, %v", list, err)
		}
	}
	h.answer = "" // the user closed the window
	if list, err := s.Pick(); err != nil || len(list) != 1 {
		t.Fatalf("got %+v, %v", list, err)
	}
	if err := os.Remove(work); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Folders(); err != nil || list[0].Problem == "" {
		t.Errorf("got %+v, %v", list, err)
	}
	if list, err := s.Unpick(work); err != nil || len(list) != 0 {
		t.Errorf("got %+v, %v", list, err)
	}
}

func TestDeveloperCleanup(t *testing.T) {
	c, h, s, clean, recycle := developerCore(t)
	work := testutil.Folder(t, c.home, "work")
	testutil.File(t, 10, work, "shop", "package.json")
	index := testutil.File(t, 2*cl, work, "shop", "node_modules", "a", "index.js")
	testutil.File(t, 10, work, "blog", "package.json")
	other := testutil.File(t, cl, work, "blog", "node_modules", "b.js")
	backup := testutil.File(t, developer.MinBackup, work, "site.zip")
	changed := testutil.File(t, developer.MinBackup, work, "db.sql")
	h.answer = work
	if _, err := s.Pick(); err != nil {
		t.Fatal(err)
	}
	f, err := s.Find()
	if err != nil || len(f.Modules) != 2 || len(f.Backups) != 2 || f.Modules[0].Name != "shop" || !f.Modules[0].NoLockfile || f.Modules[0].LastActivity == 0 {
		t.Fatalf("got %+v, %v", f, err)
	}
	for _, ids := range [][]int{nil, {-1}, {2}, {0, 0}} {
		if _, err := s.PreviewModules(f.Number, ids); err == nil {
			t.Errorf("%v should be refused", ids)
		}
	}
	if _, err := s.PreviewModules(f.Number+1, []int{0}); err != errOldPreview {
		t.Errorf("got %v", err)
	}
	p, err := s.PreviewModules(f.Number, []int{0})
	if err != nil || len(p.Found) != 1 || p.Found[0].Category != "0" || p.Found[0].Size != 2*cl {
		t.Fatalf("got %+v, %v", p, err)
	}
	// A check on the Clean Up screen must not end this preview.
	if _, err := clean.Check(testDrive()); err != nil {
		t.Fatal(err)
	}
	if page, err := clean.Files(p.Number, "0", 0, 10); err != nil || page.Total != 1 || page.Rows[0].Path != index {
		t.Fatalf("got %+v, %v", page, err)
	}
	if _, err := clean.Clean(p.Number, []string{"1"}, false); err == nil || !testutil.Exists(other) {
		t.Fatal("a folder that wasn't previewed must stay")
	}
	r, err := clean.Clean(p.Number, []string{"0"}, false)
	if err != nil || r.Freed != 2*cl || testutil.Exists(filepath.Join(work, "shop", "node_modules")) || !testutil.Exists(other) {
		t.Fatalf("got %+v, %v", r, err)
	}
	if _, err := clean.Clean(p.Number, []string{"0"}, false); err == nil {
		t.Error("a preview works once")
	}

	ids := []int{0, 1}
	if err := os.WriteFile(changed, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PrepareBackups(f.Number, ids)
	if err != nil || plan.Count != 1 {
		t.Fatalf("got %+v, %v", plan, err)
	}
	moved, err := recycle.Move(plan.Number)
	if err != nil || moved.Moved != 1 || moved.Summary != nil || testutil.Exists(backup) || !testutil.Exists(changed) {
		t.Fatalf("got %+v, %v", moved, err)
	}
	logs, _ := filepath.Glob(filepath.Join(c.home, "Local", "LaytzPC Cleaner", "logs", "*"))
	data, err := os.ReadFile(logs[0])
	if err != nil || !strings.Contains(string(data), `"old-backups"`) || !strings.Contains(string(data), `"node-modules"`) {
		t.Errorf("got %s, %v", data, err)
	}
}

func TestToolsThroughTheService(t *testing.T) {
	c, _, s, _, _ := developerCore(t)
	list, err := s.Tools()
	if err != nil || len(list.Tools) != 4 || len(list.Docker) != 0 {
		t.Fatalf("got %+v, %v", list, err)
	}
	for _, tool := range list.Tools {
		if tool.Command == "" || !strings.Contains(tool.Problem, "Not installed") {
			t.Errorf("got %+v", tool)
		}
	}
	for _, id := range []string{"", "npm-cache-folder", "docker system prune"} {
		if _, err := s.RunTool(id); err == nil {
			t.Errorf("%q should be refused", id)
		}
	}
	ran := filepath.Join(c.home, "ran.txt")
	cache := testutil.File(t, cl, c.home, "npm-cache", "_cacache", "x")
	script := "@echo off\r\nif \"%1\"==\"config\" (echo " + filepath.Join(c.home, "npm-cache") + ") else (echo %*>\"" + ran + "\"& del \"" + cache + "\")\r\n"
	if err := os.WriteFile(filepath.Join(c.home, "Tools", "npm.cmd"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := s.RunTool(list.Tools[0].ID)
	if err != nil || r.Freed != cl || r.Problem != "" {
		t.Fatalf("got %+v, %v", r, err)
	}
	if data, _ := os.ReadFile(ran); strings.TrimSpace(string(data)) != "cache clean --force" {
		t.Errorf("ran %q", data)
	}
}
