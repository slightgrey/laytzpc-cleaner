package winapi

import (
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// BinLimits are the user's Recycle Bin settings for one drive.
type BinLimits struct {
	Off      bool  // files are deleted permanently instead of recycled
	Capacity int64 // the most the bin may hold, in bytes
}

// RecycleBinLimits reads the Recycle Bin settings for a drive such as C:\.
func RecycleBinLimits(drive string) (BinLimits, error) {
	var l BinLimits
	root, err := windows.UTF16PtrFromString(drive)
	if err != nil {
		return l, err
	}
	volume := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(root, &volume[0], uint32(len(volume))); err != nil {
		return l, err
	}
	name := windows.UTF16ToString(volume) // \\?\Volume{...}\
	id := strings.TrimSuffix(strings.TrimPrefix(name, `\\?\Volume`), `\`)
	var total uint64
	if err := windows.GetDiskFreeSpaceEx(root, nil, &total, nil); err != nil {
		return l, err
	}
	l.Capacity = defaultBinCapacity(int64(total))

	const settings = `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`
	if v, ok := registryNumber(registry.CURRENT_USER, settings+id, "MaxCapacity"); ok {
		l.Capacity = int64(v) << 20
	}
	if v, ok := registryNumber(registry.CURRENT_USER, settings+id, "NukeOnDelete"); ok && v != 0 {
		l.Off = true
	}
	const policies = `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if v, ok := registryNumber(hive, policies, "NoRecycleFiles"); ok && v != 0 {
			l.Off = true
		}
		if v, ok := registryNumber(hive, policies, "RecycleBinSize"); ok && v <= 100 {
			l.Capacity = min(l.Capacity, int64(total)/100*int64(v))
		}
	}
	return l, nil
}

// defaultBinCapacity is what Windows uses until the setting is saved: 10% of
// the first 40 GB and 5% of the rest.
func defaultBinCapacity(total int64) int64 {
	const first = 40 << 30
	return min(total, first)/10 + max(total-first, 0)/20
}

func registryNumber(hive registry.Key, path, name string) (uint64, bool) {
	key, err := registry.OpenKey(hive, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer key.Close()
	v, _, err := key.GetIntegerValue(name)
	return v, err == nil
}
