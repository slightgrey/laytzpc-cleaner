package winapi

import "golang.org/x/sys/windows"

// ReadDirForTest lets tests choose the simple listing used on FAT drives.
func ReadDirForTest(path string, simple bool, fn func(*DirEntry) bool) error {
	class := uint32(windows.FileIdExtdDirectoryInfo)
	if simple {
		class = windows.FileFullDirectoryInfo
	}
	return readDir(path, make([]byte, DirBufferSize), class, fn)
}
