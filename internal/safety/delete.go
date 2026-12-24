package safety

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// Reasons for skipping an item. They are shown to the user and logged.
const (
	SkipInUse     = "Another program is using it."
	SkipReadOnly  = "It is marked read-only."
	SkipChanged   = "It changed after the preview."
	SkipGone      = "It was already gone."
	SkipMoved     = "Its location changed after the preview."
	SkipLink      = "It is a link to another place."
	SkipOnline    = "It is stored online only."
	SkipExcluded  = "It is on your exclude list."
	SkipOutside   = "It is outside the folders this app may clean."
	SkipDenied    = "Windows doesn't allow this app to remove it."
	SkipNotEmpty  = "Some of its contents were kept."
	SkipUnknown   = "Windows didn't give enough details to remove it safely."
	skipNotOnDisk = "This drive can't confirm which file this is, so it was left alone."
)

// Deleter removes items after checking them. It is the only type that deletes.
type Deleter struct {
	Guard    *Guard
	Excludes *Excludes

	// beforeOpen lets tests change things at the worst possible moment.
	beforeOpen func(path string)
}

// Delete permanently removes one item that a preview listed. Everything is
// checked on an open handle, and that same handle is used to delete.
func (d *Deleter) Delete(item Item, scope Scope) Outcome {
	return d.remove(item, scope)
}

// Allowed returns why an item would be refused because of where it is, or "".
// Previews use it so that they only show what can really be removed.
func (d *Deleter) Allowed(item Item, scope Scope) string {
	return d.check(item.Path, scope, item.Folder)
}

// check looks at everything that depends only on the path.
func (d *Deleter) check(path string, scope Scope, folder bool) string {
	if !isLocal(scope.Base) || scope.Match == nil || !Inside(scope.Base, path) {
		return SkipOutside
	}
	parts, base := segments(path), segments(scope.Base)
	for _, part := range parts {
		if part == "" || part == ".." {
			return SkipOutside
		}
	}
	if !scope.Match(relative(path, len(base)), folder) {
		return SkipOutside
	}
	if reason := d.Guard.Check(path, true); reason != "" {
		return reason
	}
	if d.Excludes.Covers(path) {
		return SkipExcluded
	}
	return ""
}

// relative drops the first n names of a path.
func relative(path string, n int) string {
	start := 0
	for i := 0; i < len(path); i++ {
		if path[i] == '\\' {
			if n--; n == 0 {
				start = i + 1
				break
			}
		}
	}
	return path[start:]
}

func (d *Deleter) remove(item Item, scope Scope) Outcome {
	if reason := d.check(item.Path, scope, item.Folder); reason != "" {
		return skipped(reason)
	}
	if d.beforeOpen != nil {
		d.beforeOpen(item.Path)
	}
	// Not sharing the file means this fails if any other program has it open.
	h, err := open(item.Path, windows.DELETE|windows.FILE_READ_ATTRIBUTES, 0)
	if err != nil {
		return skipped(explain(err))
	}
	defer windows.CloseHandle(h)
	state, reason := d.verify(h, item, scope.links)
	if reason != "" {
		return skipped(reason)
	}
	// The path of the open item is what counts, not the path it was opened by.
	if reason := d.check(state.path, scope, item.Folder); reason != "" {
		return skipped(reason)
	}
	// This form refuses read-only files and folders that aren't empty.
	info := struct{ DeleteFile uint8 }{1}
	if err := windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, (*byte)(unsafe.Pointer(&info)), 1); err != nil {
		return skipped(explain(err))
	}
	return Outcome{Done: true, Freed: state.frees}
}

type opened struct {
	path  string
	frees int64
}

// verify compares an open item with what the preview showed.
func (d *Deleter) verify(h windows.Handle, item Item, allowLink bool) (opened, string) {
	var s opened
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return s, SkipUnknown
	}
	entry := winapi.DirEntry{Attributes: info.FileAttributes}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		var tag struct{ Attributes, Tag uint32 }
		if err := windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))); err != nil {
			return s, SkipUnknown
		}
		entry.ReparseTag = tag.Tag
		switch {
		case entry.IsLink():
			if !allowLink {
				return s, SkipLink
			}
		case !entry.IsCloud():
			return s, SkipUnknown // an unknown kind of reparse point
		}
	}
	if entry.IsOnlineOnly() {
		return s, SkipOnline
	}
	if entry.IsDir() != item.Folder || entry.IsLink() != item.Link {
		return s, SkipChanged
	}
	// Read-only on a folder only means it has a custom icon or view.
	if !item.Folder && info.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 {
		return s, SkipReadOnly
	}
	var id struct {
		Volume uint64
		File   [16]byte
	}
	if err := windows.GetFileInformationByHandleEx(h, windows.FileIdInfo, (*byte)(unsafe.Pointer(&id)), uint32(unsafe.Sizeof(id))); err != nil || item.FileID == ([16]byte{}) {
		return s, skipNotOnDisk
	}
	if id.File != item.FileID {
		return s, SkipChanged
	}
	size := int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow)
	modified := int64(info.LastWriteTime.HighDateTime)<<32 | int64(info.LastWriteTime.LowDateTime)
	// A folder's date changes when its files are removed, so only files compare.
	if !item.Folder && (size != item.Size || modified != item.Modified) {
		return s, SkipChanged
	}
	var standard struct {
		Allocation, End int64
		Links           uint32
		Pending, IsDir  uint8
		_               [2]byte
	}
	if err := windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo, (*byte)(unsafe.Pointer(&standard)), uint32(unsafe.Sizeof(standard))); err != nil {
		return s, SkipUnknown
	}
	if standard.Links == 1 && !item.Folder {
		s.frees = standard.Allocation
	}
	path, err := winapi.FinalPath(h)
	if err != nil {
		return s, SkipUnknown
	}
	if !Same(path, item.Path) {
		return s, SkipMoved
	}
	s.path = path
	return s, ""
}

func open(path string, access, share uint32) (windows.Handle, error) {
	if !isLocal(path) {
		return windows.InvalidHandle, errBadPath
	}
	name, err := windows.UTF16PtrFromString(winapi.ExtendedPath(path))
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_NO_RECALL, 0)
}

func explain(err error) string {
	switch {
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION), errors.Is(err, windows.ERROR_LOCK_VIOLATION), errors.Is(err, windows.ERROR_USER_MAPPED_FILE):
		return SkipInUse
	case errors.Is(err, windows.ERROR_FILE_NOT_FOUND), errors.Is(err, windows.ERROR_PATH_NOT_FOUND):
		return SkipGone
	case errors.Is(err, windows.ERROR_DIR_NOT_EMPTY):
		return SkipNotEmpty
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return SkipDenied
	case errors.Is(err, windows.ERROR_DELETE_PENDING):
		return SkipGone
	}
	return "Windows reported a problem: " + err.Error()
}
