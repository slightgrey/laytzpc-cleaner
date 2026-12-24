// Package testutil builds temporary folders for tests. Only tests may import
// it. Everything it creates sits inside the test's own temporary folder, which
// Go removes afterwards.
package testutil

import (
	"bytes"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// Cluster is the usual smallest unit of space on an NTFS drive.
const Cluster = 4096

// Dir returns the real path of a new temporary folder.
func Dir(t testing.TB) string {
	t.Helper()
	dir, err := winapi.RealPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// inside stops a test from ever writing outside temporary folders.
func inside(t testing.TB, path string) string {
	t.Helper()
	temp, err := winapi.RealPath(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(temp, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatalf("refusing to touch %s: it is outside the temporary folder", path)
	}
	return winapi.ExtendedPath(path)
}

// Folder creates a folder and any missing parents.
func Folder(t testing.TB, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(inside(t, path), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// File creates a file of the given size.
func File(t testing.TB, size int, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	Folder(t, filepath.Dir(path))
	if err := os.WriteFile(inside(t, path), bytes.Repeat([]byte{'x'}, size), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// HardLink gives an existing file a second name.
func HardLink(t testing.TB, target, link string) {
	t.Helper()
	if err := os.Link(inside(t, target), inside(t, link)); err != nil {
		t.Fatal(err)
	}
}

// Junction creates a folder link. It needs no special permission.
func Junction(t testing.TB, target, link string) {
	t.Helper()
	inside(t, link)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

// Symlink creates a symbolic link, or skips the test if Windows doesn't allow it.
func Symlink(t testing.TB, target, link string) {
	t.Helper()
	if err := os.Symlink(target, inside(t, link)); err != nil {
		t.Skipf("Windows doesn't allow creating symlinks here: %v", err)
	}
}

// AddAttributes adds file attributes such as read-only or offline.
func AddAttributes(t testing.TB, path string, attrs uint32) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(inside(t, path))
	if err != nil {
		t.Fatal(err)
	}
	old, err := windows.GetFileAttributes(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(name, old|attrs); err != nil {
		t.Fatal(err)
	}
}

// DenyListing stops the current user from listing a folder until the test ends.
func DenyListing(t testing.TB, path string) {
	t.Helper()
	inside(t, path)
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("icacls", path, "/deny", "*"+me.Uid+":(RD)").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if out, err := exec.Command("icacls", path, "/remove:d", "*"+me.Uid).CombinedOutput(); err != nil {
			t.Errorf("restore permissions: %v: %s", err, out)
		}
	})
}

// Lock keeps a file open so that nothing else can open its contents.
func Lock(t testing.TB, path string) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(inside(t, path))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
}

// Exists reports whether a file or folder is still there.
func Exists(path string) bool {
	_, err := os.Lstat(winapi.ExtendedPath(path))
	return err == nil
}

// SparseFile creates a file that is long but uses almost no space.
func SparseFile(t testing.TB, size int64, parts ...string) string {
	t.Helper()
	path := File(t, Cluster, parts...)
	f, err := os.OpenFile(inside(t, path), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var n uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	return path
}

// SizeOnDisk asks Windows how much space a file uses.
func SizeOnDisk(t testing.TB, path string) int64 {
	t.Helper()
	name, err := windows.UTF16PtrFromString(inside(t, path))
	if err != nil {
		t.Fatal(err)
	}
	var high uint32
	low, _, callErr := procGetCompressedFileSize.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF && callErr != windows.ERROR_SUCCESS {
		t.Fatal(callErr)
	}
	return int64(high)<<32 | int64(uint32(low))
}

var procGetCompressedFileSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// ClearReadOnly removes the read-only mark so that the test folder can be removed.
func ClearReadOnly(t testing.TB, path string) {
	t.Helper()
	if err := os.Chmod(inside(t, path), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Age sets a file's or folder's created and modified dates to some hours ago.
func Age(t testing.TB, path string, created, modified int) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(inside(t, path))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	ago := func(hours int) *windows.Filetime {
		ft := windows.NsecToFiletime(time.Now().Add(-time.Duration(hours) * time.Hour).UnixNano())
		return &ft
	}
	if err := windows.SetFileTime(h, ago(created), nil, ago(modified)); err != nil {
		t.Fatal(err)
	}
}
