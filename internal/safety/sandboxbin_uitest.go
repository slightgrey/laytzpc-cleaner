//go:build uitest

package safety

import (
	"errors"
	"os"
	"path/filepath"
)

// sandboxBin stands in for the Recycle Bin in the uitest build, so that UI
// tests never touch the real one. It is never part of a normal build.
type sandboxBin struct{ folder, sandbox string }

// SandboxBin keeps recycled files in a folder and refuses files outside sandbox.
func SandboxBin(folder, sandbox string) *sandboxBin { return &sandboxBin{folder, sandbox} }

func (b *sandboxBin) Recycle(path string, _ int64) error {
	sandbox, err := Resolve(b.sandbox)
	if err != nil || !Inside(sandbox, path) {
		return errors.New("outside the test folder")
	}
	if err := os.MkdirAll(b.folder, 0o755); err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(b.folder, filepath.Base(path)))
}

func (b *sandboxBin) Holds(path string) bool {
	folder, err := Resolve(b.folder)
	return err == nil && Inside(folder, path)
}

func (b *sandboxBin) Contents(drive string) (BinContents, error) {
	c := BinContents{Drive: drive}
	if drive != `C:\` {
		return c, nil
	}
	files, err := os.ReadDir(b.folder)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	for _, f := range files {
		info, err := f.Info()
		if err != nil {
			return c, err
		}
		c.Items++
		c.Size += info.Size()
	}
	return c, err
}

func (b *sandboxBin) Empty(string) error {
	files, err := os.ReadDir(b.folder)
	for _, f := range files {
		err = errors.Join(err, os.Remove(filepath.Join(b.folder, f.Name())))
	}
	return err
}
