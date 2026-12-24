package app

import (
	"strings"
	"testing"

	"laytzpc-cleaner/internal/testutil"
)

func TestHistoryMatchesTheResults(t *testing.T) {
	c := testCore(t, &fakeHost{})
	first := c.old(t, "Temp", "a.tmp")
	second := c.old(t, "Temp", "old folder", "b.tmp")
	locked := c.old(t, "Temp", "used folder", "locked.tmp")
	testutil.Age(t, strings.TrimSuffix(second, `\b.tmp`), 100, 100)
	testutil.Age(t, strings.TrimSuffix(locked, `\locked.tmp`), 100, 100)
	s, h := NewCleanService(c.Core), NewHistoryService(c.Core)
	if past, err := h.Load(); err != nil || len(past.Cleanups) != 0 {
		t.Fatalf("got %+v, %v", past, err)
	}
	p, err := s.Check(testDrive())
	if err != nil {
		t.Fatal(err)
	}
	testutil.Lock(t, locked)
	r, err := s.Clean(p.Number, []string{"user-temp"}, false)
	if err != nil {
		t.Fatal(err)
	}
	past, err := h.Load()
	if err != nil || len(past.Cleanups) != 1 || past.Unread != 0 {
		t.Fatalf("got %+v, %v", past, err)
	}
	got, want := past.Cleanups[0], r.Reports[0]
	part := got.Parts[0]
	if got.State != "finished" || part.Removed != want.Removed || part.Freed != want.Freed || part.Skipped != int64(want.Skipped) || want.Skipped != 1 || want.Removed != 2 || part.Name != "Temporary files left by apps" {
		t.Errorf("history says %+v, the results say %+v", got, want)
	}
	there, err := h.Lines(got.ID, true, 0, 10)
	here, _ := s.Skipped(r.Number, "user-temp", 0, 10)
	if err != nil || there.Total != here.Total || there.Rows[0].Path != here.Rows[0].Path || there.Rows[0].Reason != here.Rows[0].Reason {
		t.Errorf("got %+v and %+v, %v", there, here, err)
	}
	done, err := h.Lines(got.ID, false, 0, 10)
	if err != nil || done.Total != 3 || done.Rows[0].Path != first && done.Rows[1].Path != first && done.Rows[2].Path != first {
		t.Errorf("got %+v, %v", done, err)
	}
	if _, err := h.Lines(`..\settings`, false, 0, 10); err == nil {
		t.Error("only a cleanup in the list can be opened")
	}
}

func TestWelcomeAppearsOnce(t *testing.T) {
	c := testCore(t, &fakeHost{})
	s := NewSettingsService(c.Core)
	if v, err := s.Load(); err != nil || v.Welcomed {
		t.Fatalf("got %+v, %v", v, err)
	}
	if v, err := s.Welcome(); err != nil || !v.Welcomed {
		t.Fatalf("got %+v, %v", v, err)
	}
	if v, err := NewSettingsService(c.Core).Load(); err != nil || !v.Welcomed {
		t.Fatalf("got %+v, %v", v, err)
	}
}
