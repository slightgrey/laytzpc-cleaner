package winapi

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Attributes that golang.org/x/sys/windows does not define.
const (
	AttrPinned             = 0x00080000
	AttrUnpinned           = 0x00100000
	attrRecallOnOpen       = 0x00040000
	attrRecallOnDataAccess = 0x00400000
	attrOnlineOnly         = windows.FILE_ATTRIBUTE_OFFLINE | attrRecallOnOpen | attrRecallOnDataAccess
	tagNameSurrogate       = 0x20000000
	tagCloudMask           = 0xFFFF0FFF
	tagCloud               = 0x9000001A
	fileTimeUnixOffset     = 116444736000000000
)

// DirEntry is one item in a folder listing. All of it comes from the listing
// itself; the item is never opened.
type DirEntry struct {
	Name       string
	Size       int64 // length of the file
	SizeOnDisk int64 // space the file uses on the drive
	Created    int64 // Windows FILETIME
	Modified   int64 // Windows FILETIME
	Attributes uint32
	ReparseTag uint32
	FileID     [16]byte
	HasFileID  bool // false on drives that don't report file IDs
}

// IsDir reports whether the entry is a folder (or a link to one).
func (e *DirEntry) IsDir() bool { return e.Attributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 }

// IsLink reports whether the entry is a symlink, junction or mount point.
// Cloud files are reparse points too, but they are not links.
func (e *DirEntry) IsLink() bool {
	return e.Attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && e.ReparseTag&tagNameSurrogate != 0
}

// IsOnlineOnly reports whether reading the entry would download it.
func (e *DirEntry) IsOnlineOnly() bool { return e.Attributes&attrOnlineOnly != 0 }

// IsCloud reports whether the entry is managed by a sync app such as OneDrive.
func (e *DirEntry) IsCloud() bool {
	return e.Attributes&(attrRecallOnOpen|attrRecallOnDataAccess|AttrPinned|AttrUnpinned) != 0 ||
		(e.Attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && e.ReparseTag&tagCloudMask == tagCloud)
}

// FileTimeToTime converts a Windows FILETIME value to a time.Time.
func FileTimeToTime(ft int64) time.Time {
	if ft <= 0 {
		return time.Time{}
	}
	return time.UnixMicro((ft - fileTimeUnixOffset) / 10)
}

// Offsets of the fields in FILE_ID_EXTD_DIR_INFO and FILE_FULL_DIR_INFO, which
// share everything up to the name length.
const (
	offCreated    = 8
	offModified   = 24
	offEndOfFile  = 40
	offAllocation = 48
	offAttributes = 56
	offNameLength = 60
	offFullEaSize = 64 // holds the reparse tag for reparse points
	offFullName   = 68
	offIDTag      = 68
	offIDFileID   = 72
	offIDName     = 88
)

// DirBufferSize is the recommended buffer size for ReadDir.
const DirBufferSize = 64 * 1024

// ReadDir lists a folder and calls fn for each item. The entry is reused, so
// fn must copy what it needs. Returning false stops the listing. A folder that
// is a link is opened as the link itself, so its target is never listed.
func ReadDir(path string, buf []byte, fn func(*DirEntry) bool) error {
	return readDir(path, buf, windows.FileIdExtdDirectoryInfo, fn)
}

func readDir(path string, buf []byte, class uint32, fn func(*DirEntry) bool) error {
	name, err := windows.UTF16PtrFromString(ExtendedPath(path))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)

	var entry DirEntry
	for first := true; ; first = false {
		err := windows.GetFileInformationByHandleEx(h, class, &buf[0], uint32(len(buf)))
		if err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				return nil
			}
			// FAT and exFAT drives have no file IDs. Use the simpler listing.
			if first && class == windows.FileIdExtdDirectoryInfo && isUnsupported(err) {
				class = windows.FileFullDirectoryInfo
				err = windows.GetFileInformationByHandleEx(h, class, &buf[0], uint32(len(buf)))
				if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
					return nil
				}
			}
			if err != nil {
				return err
			}
		}
		if !eachEntry(buf, class, &entry, fn) {
			return nil
		}
	}
}

func isUnsupported(err error) bool {
	return errors.Is(err, windows.ERROR_INVALID_PARAMETER) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) ||
		errors.Is(err, windows.ERROR_INVALID_FUNCTION) || errors.Is(err, windows.ERROR_INVALID_LEVEL)
}

func eachEntry(buf []byte, class uint32, entry *DirEntry, fn func(*DirEntry) bool) bool {
	for pos := 0; ; {
		rec := buf[pos:]
		*entry = DirEntry{
			Created:    int64At(rec, offCreated),
			Modified:   int64At(rec, offModified),
			Size:       int64At(rec, offEndOfFile),
			SizeOnDisk: int64At(rec, offAllocation),
			Attributes: uint32At(rec, offAttributes),
		}
		nameAt := offFullName
		if class == windows.FileIdExtdDirectoryInfo {
			nameAt = offIDName
			entry.ReparseTag = uint32At(rec, offIDTag)
			copy(entry.FileID[:], rec[offIDFileID:offIDFileID+16])
			entry.HasFileID = entry.FileID != [16]byte{}
		} else if entry.Attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			entry.ReparseTag = uint32At(rec, offFullEaSize)
		}
		chars := int(uint32At(rec, offNameLength)) / 2
		if chars > 0 {
			raw := rec[nameAt : nameAt+chars*2]
			entry.Name = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&raw[0])), chars))
		}
		if entry.Name != "." && entry.Name != ".." && entry.Name != "" {
			if !fn(entry) {
				return false
			}
		}
		next := int(uint32At(rec, 0))
		if next == 0 {
			return true
		}
		pos += next
	}
}

func int64At(b []byte, off int) int64 {
	b = b[off : off+8]
	return int64(uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56)
}

func uint32At(b []byte, off int) uint32 {
	b = b[off : off+4]
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
