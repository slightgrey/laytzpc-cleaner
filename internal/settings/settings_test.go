package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"laytzpc-cleaner/internal/testutil"
)

func TestSaveAndLoad(t *testing.T) {
	folder := filepath.Join(testutil.Dir(t), "app")
	s := NewStore(folder)
	if v, err := s.Load(); err != nil || len(v.Excludes) != 0 {
		t.Fatalf("got %+v, %v", v, err)
	}
	if _, err := s.Change(func(v *Settings) { v.Excludes = append(v.Excludes, `D:\Keep`) }); err != nil {
		t.Fatal(err)
	}
	if v, err := NewStore(folder).Load(); err != nil || len(v.Excludes) != 1 || v.Excludes[0] != `D:\Keep` {
		t.Fatalf("got %+v, %v", v, err)
	}
}

func TestDamagedSettings(t *testing.T) {
	folder := testutil.Dir(t)
	for _, text := range []string{"", "{", `{"version":1,"excludes":"x"}`, `{"version":2}`, `{}`, `{"version":1,"excludes":["relative"]}`} {
		if err := os.WriteFile(filepath.Join(folder, fileName), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		s := NewStore(folder)
		if _, err := s.Load(); !errors.Is(err, ErrDamaged) {
			t.Errorf("%q: got %v", text, err)
		}
		if _, err := s.Change(func(*Settings) {}); !errors.Is(err, ErrDamaged) {
			t.Errorf("%q: a damaged file must not be overwritten by a change", text)
		}
	}
	s := NewStore(folder)
	if _, err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err != nil {
		t.Fatal(err)
	}
}
