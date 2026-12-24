package logger

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/testutil"
)

func lines(t *testing.T, folder string) []Entry {
	t.Helper()
	f, err := os.Open(filepath.Join(folder, safety.LogName(time.Now())))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var list []Entry
	for scan := bufio.NewScanner(f); scan.Scan(); {
		var e Entry
		if err := json.Unmarshal(scan.Bytes(), &e); err != nil {
			t.Fatalf("%v: %s", err, scan.Text())
		}
		list = append(list, e)
	}
	return list
}

func TestEveryLineIsWrittenAtOnce(t *testing.T) {
	folder := filepath.Join(testutil.Dir(t), "logs")
	s, err := New(folder).Start()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(Entry{Category: "user-temp", Path: "C:\\a \"b\"\n.tmp", Size: 5, Result: Deleted}); err != nil {
		t.Fatal(err)
	}
	// The session is still open, as it would be after a crash.
	got := lines(t, folder)
	if len(got) != 2 || got[0].Result != Started || got[1].Path != "C:\\a \"b\"\n.tmp" || got[1].Session != got[0].Session {
		t.Fatalf("got %+v", got)
	}
	if err := s.Close(true); err != nil {
		t.Fatal(err)
	}
	if got := lines(t, folder); got[2].Result != Cancelled {
		t.Fatalf("got %+v", got)
	}
}

func TestDeleteOldWithoutLogs(t *testing.T) {
	if err := New(filepath.Join(testutil.Dir(t), "none")).DeleteOld(); err != nil {
		t.Fatal(err)
	}
}
