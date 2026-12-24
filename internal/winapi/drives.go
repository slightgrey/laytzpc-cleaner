package winapi

import (
	"golang.org/x/sys/windows"
)

// DriveKind says what sort of drive a drive letter is.
type DriveKind string

const (
	DriveFixed     DriveKind = "fixed"
	DriveRemovable DriveKind = "removable"
	DriveNetwork   DriveKind = "network"
	DriveOther     DriveKind = "other"
)

// Drive describes one drive letter.
type Drive struct {
	Root       string // for example C:\
	Label      string
	FileSystem string
	Kind       DriveKind
	Total      int64
	Free       int64
	Ready      bool // false for an empty card reader, for example
}

// KindOfDrive returns the kind of the drive at root, for example C:\.
func KindOfDrive(root string) DriveKind {
	name, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return DriveOther
	}
	switch windows.GetDriveType(name) {
	case windows.DRIVE_FIXED:
		return DriveFixed
	case windows.DRIVE_REMOVABLE:
		return DriveRemovable
	case windows.DRIVE_REMOTE:
		return DriveNetwork
	}
	return DriveOther
}

// Drives lists every drive letter. Network drives are listed but not queried,
// because an unreachable one can hang for a long time.
func Drives() ([]Drive, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var drives []Drive
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		d := Drive{Root: string(rune('A'+i)) + `:\`}
		d.Kind = KindOfDrive(d.Root)
		if d.Kind != DriveNetwork {
			fillDrive(&d)
		}
		drives = append(drives, d)
	}
	return drives, nil
}

func fillDrive(d *Drive) {
	root, err := windows.UTF16PtrFromString(d.Root)
	if err != nil {
		return
	}
	var free, total uint64
	if windows.GetDiskFreeSpaceEx(root, &free, &total, nil) != nil {
		return
	}
	d.Free, d.Total, d.Ready = int64(free), int64(total), true
	label := make([]uint16, windows.MAX_PATH+1)
	system := make([]uint16, windows.MAX_PATH+1)
	if windows.GetVolumeInformation(root, &label[0], uint32(len(label)), nil, nil, nil, &system[0], uint32(len(system))) == nil {
		d.Label = windows.UTF16ToString(label)
		d.FileSystem = windows.UTF16ToString(system)
	}
}
