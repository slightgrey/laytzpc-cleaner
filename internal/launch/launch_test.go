package launch

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/testutil"
)

func TestTheInstallerCannotBeSwapped(t *testing.T) {
	path := testutil.File(t, 200_000, testutil.Dir(t), "setup.exe")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	h, err := lock(path, sum)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("bad"), 0o644); err == nil {
		t.Error("the file could be changed after the check")
	}
	if err := os.Rename(path, path+".old"); err == nil {
		t.Error("the file could be replaced after the check")
	}
	if err := os.Rename(filepath.Dir(path), filepath.Dir(path)+"-old"); err == nil {
		t.Error("the folder could be replaced after the check")
	}
	windows.CloseHandle(h)

	data[len(data)-1]++
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Installer(path, sum); !errors.Is(err, ErrChanged) {
		t.Fatalf("a changed file must not be started: %v", err)
	}
}
