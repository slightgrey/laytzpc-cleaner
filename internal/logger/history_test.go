package logger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/testutil"
)

func TestHistory(t *testing.T) {
	folder := filepath.Join(testutil.Dir(t), "logs")
	l := New(folder)
	if list, _, err := l.History(); err != nil || len(list) != 0 {
		t.Fatalf("got %+v, %v", list, err)
	}
	write := func(end func(Record) error, entries ...Entry) {
		t.Helper()
		r, err := l.Start()
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if err := r.Write(e); err != nil {
				t.Fatal(err)
			}
		}
		if err := end(r); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond) // sessions are named after the time
	}
	finish := func(r Record) error { return r.Close(false) }
	write(finish,
		Entry{Category: "user-temp", Path: `C:\t\a`, Size: 10, Items: 1, Freed: 10, Result: Deleted},
		Entry{Category: "user-temp", Path: `C:\t\two names`, Size: 10, Items: 1, Result: Deleted},
		Entry{Category: "user-temp", Path: `C:\t\sub`, Result: Deleted},
		Entry{Category: "user-temp", Path: `C:\t\b`, Size: 5, Items: 1, Result: Skipped, Reason: safety.SkipInUse},
		Entry{Category: "user-temp", Path: `C:\t`, Result: Skipped, Reason: safety.SkipNotEmpty},
		Entry{Category: "recycle-bin", Path: `C:\$Recycle.Bin`, Size: 70, Items: 7, Freed: 70, Result: Emptied})
	write(func(r Record) error { return r.Close(true) },
		Entry{Category: "big-files", Path: `C:\v.mp4`, Size: 99, Items: 1, Result: Recycled})
	write(func(r Record) error { return r.(*Session).file.Close() }, // a crash
		Entry{Category: "npm-cache", Path: "npm cache clean --force", Size: 3, Result: Running})
	if err := l.Note("", "not a cleanup"); err != nil {
		t.Fatal(err)
	}

	// A line that a crash cut off must not damage the next one.
	path := filepath.Join(folder, safety.LogName(time.Now()))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-`)
	f.Close()
	write(finish, Entry{Category: "npm-cache", Path: "npm cache clean --force", Result: Running},
		Entry{Category: "npm-cache", Path: "npm cache clean --force", Size: 8, Freed: 8, Result: Ran})
	if err := os.WriteFile(filepath.Join(folder, "other.jsonl"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	list, unread, err := l.History()
	if err != nil || unread != 1 || len(list) != 4 {
		t.Fatalf("got %d cleanups, %d unread, %v", len(list), unread, err)
	}
	clean, moved, crashed, tool := list[3], list[2], list[1], list[0]
	if clean.End != Finished || len(clean.Parts) != 2 || clean.Parts[0] != (PastPart{Category: "user-temp", Removed: 2, Freed: 10, Skipped: 1}) || clean.Parts[1] != (PastPart{Category: "recycle-bin", Removed: 7, Freed: 70}) {
		t.Errorf("got %+v", clean)
	}
	if moved.End != Cancelled || moved.Parts[0] != (PastPart{Category: "big-files", Moved: 1, MovedSize: 99}) {
		t.Errorf("got %+v", moved)
	}
	if crashed.End != "" || !crashed.Parts[0].Ran || tool.End != Finished || tool.Parts[0].Freed != 8 {
		t.Errorf("got %+v and %+v", crashed, tool)
	}
	if lines, total, err := clean.Lines(false, 1, 2); err != nil || total != 4 || len(lines) != 2 || lines[0].Path != `C:\t\two names` || lines[1].Path != `C:\t\sub` {
		t.Errorf("got %+v, %d, %v", lines, total, err)
	}
	if lines, total, err := clean.Lines(true, 0, 50); err != nil || total != 1 || lines[0].Reason != safety.SkipInUse {
		t.Errorf("got %+v, %d, %v", lines, total, err)
	}
	if lines, _, err := clean.Lines(true, 9, 50); err != nil || len(lines) != 0 {
		t.Errorf("got %+v, %v", lines, err)
	}
}
