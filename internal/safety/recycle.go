package safety

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// Reasons why a file can't go to the Recycle Bin.
const (
	SkipNoBin      = "This drive has no Recycle Bin, so the file was left in place. Delete it in File Explorer if you're sure."
	SkipTooLarge   = "Windows can't put this file in the Recycle Bin, usually because it's too large. It was left in place. Delete it in File Explorer if you're sure."
	SkipNoRoom     = "The Recycle Bin on this drive doesn't have enough room left. Windows would permanently delete older items to make space, so the file was left in place. Empty the Recycle Bin first."
	SkipBinOff     = "Windows is set to delete files permanently instead of using the Recycle Bin, so the file was left in place."
	SkipBinFailed  = "Windows couldn't move this file to the Recycle Bin. It was left in place. Close programs that use it, then try again."
	SkipBinUnknown = "Windows didn't confirm that the file is in the Recycle Bin. Check the Recycle Bin before you continue."
	SkipNotFile    = "Only files can be moved to the Recycle Bin here."
)

// Recycler moves one file to the Recycle Bin, or leaves it alone.
type Recycler interface {
	Recycle(path string, size int64) error
	// Holds reports whether a path is inside the Recycle Bin.
	Holds(path string) bool
}

var (
	errWouldDelete = errors.New("Windows would delete the file permanently")
	errNoRoom      = errors.New("the Recycle Bin would push out older items")
	errBinOff      = errors.New("the Recycle Bin is turned off")
	errStopped     = errors.New("stopped before anything was moved")
)

// CheckFile returns why a file chosen by the user can't be recycled, or "".
// The path must be real.
func (d *Deleter) CheckFile(path string) string {
	if reason := d.Guard.Check(path, false); reason != "" {
		return reason
	}
	if d.Excludes.Covers(path) {
		return SkipExcluded
	}
	return ""
}

// Look records a file chosen by the user, so that it can be shown for
// confirmation and compared again before it is recycled.
func (d *Deleter) Look(path string) (Item, string) {
	path, err := Resolve(path)
	if err != nil {
		return Item{}, explain(err)
	}
	if reason := d.CheckFile(path); reason != "" {
		return Item{}, reason
	}
	cut := strings.LastIndexByte(path, '\\')
	folder, name := path[:cut+1], path[cut+1:]
	var item Item
	var reason string
	err = winapi.ReadDir(folder, make([]byte, winapi.DirBufferSize), func(e *winapi.DirEntry) bool {
		if e.Name != name {
			return true
		}
		item = NewItem(folder, e)
		switch {
		case e.IsLink():
			reason = SkipLink
		case e.IsDir():
			reason = SkipNotFile
		case e.IsOnlineOnly():
			reason = SkipOnline
		case e.Attributes&windows.FILE_ATTRIBUTE_READONLY != 0:
			reason = SkipReadOnly
		}
		return false
	})
	switch {
	case err != nil:
		return Item{}, explain(err)
	case item.Path == "":
		return Item{}, SkipGone
	}
	return item, reason
}

// Recycle moves a file chosen by the user to the Recycle Bin.
//
// Windows can only recycle by path, not through an open handle. So the file is
// checked on an open handle that stays open during the move: Windows doesn't
// allow any parent folder of an open file to be renamed or replaced. The same
// handle then shows where the file ended up.
func (d *Deleter) Recycle(item Item, bin Recycler) Outcome {
	if item.Folder {
		return skipped(SkipNotFile)
	}
	if reason := d.CheckFile(item.Path); reason != "" {
		return skipped(reason)
	}
	if d.beforeOpen != nil {
		d.beforeOpen(item.Path)
	}
	// First make sure that no other program has the file open.
	alone, err := open(item.Path, windows.DELETE|windows.FILE_READ_ATTRIBUTES, 0)
	if err != nil {
		return skipped(explain(err))
	}
	windows.CloseHandle(alone)

	h, err := open(item.Path, windows.FILE_READ_ATTRIBUTES|windows.FILE_READ_DATA, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE)
	if err != nil {
		return skipped(explain(err))
	}
	defer windows.CloseHandle(h)
	state, reason := d.verify(h, item, false)
	if reason != "" {
		return skipped(reason)
	}
	if reason := d.CheckFile(state.path); reason != "" {
		return skipped(reason)
	}
	if winapi.KindOfDrive(state.path[:3]) != winapi.DriveFixed {
		return skipped(SkipNoBin)
	}
	moveErr := bin.Recycle(state.path, max(item.Size, item.SizeOnDisk))
	now, err := winapi.FinalPath(h)
	switch {
	case err == nil && bin.Holds(now):
		return Outcome{Done: true}
	case err == nil && Same(now, state.path) && !deletePending(h):
		return skipped(explainBin(moveErr))
	}
	return skipped(SkipBinUnknown)
}

// Holds reports whether a path is inside the Recycle Bin of its drive.
func (ShellBin) Holds(path string) bool {
	p := segments(path)
	return len(p) > 2 && p[1] == "$RECYCLE.BIN"
}

func explainBin(err error) string {
	switch {
	case errors.Is(err, errWouldDelete):
		return SkipTooLarge
	case errors.Is(err, errNoRoom):
		return SkipNoRoom
	case errors.Is(err, errBinOff):
		return SkipBinOff
	}
	return SkipBinFailed
}

func deletePending(h windows.Handle) bool {
	var standard struct {
		Allocation, End int64
		Links           uint32
		Pending, IsDir  uint8
		_               [2]byte
	}
	err := windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo, (*byte)(unsafe.Pointer(&standard)), uint32(unsafe.Sizeof(standard)))
	return err != nil || standard.Pending != 0
}

// ShellBin is the real Windows Recycle Bin.
type ShellBin struct {
	// dryRun stops every move just before it happens. Tests use it so that
	// they never add anything to the user's Recycle Bin.
	dryRun bool
}

// Values from the Windows SDK, ShObjIdl_core.h and shellapi.h.
const (
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoErrorUI       = 0x0400
	fofWarnPermanent   = 0x4000
	fofxRecycle        = 0x00080000
	fofxEarlyFailure   = 0x00100000
	tsfRecyclePossible = 0x80

	hrOK          = 0
	hrNoInterface = 0x80004002
	hrAbort       = 0x80004004

	opAdvise        = 3
	opUnadvise      = 4
	opSetFlags      = 5
	opDeleteItem    = 18
	opPerform       = 21
	sinkMethods     = 19
	sinkPreDelete   = 11
	clsctxAll       = 0x17
	comRelease      = 2
	itemFromPathSym = "SHCreateItemFromParsingName"
)

var (
	clsidFileOperation = windows.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidFileOperation   = windows.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13, Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidProgressSink    = windows.GUID{Data1: 0x04b0f1a7, Data2: 0x9490, Data3: 0x44bc, Data4: [8]byte{0x96, 0xe1, 0x42, 0x96, 0xa3, 0x12, 0x52, 0xe2}}
	iidShellItem       = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	iidUnknown         = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procItemFromPath     = shell32.NewProc(itemFromPathSym)
	procQueryRecycleBin  = shell32.NewProc("SHQueryRecycleBinW")
	procEmptyRecycleBin  = shell32.NewProc("SHEmptyRecycleBinW")
	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
)

// comObject is a pointer to a Windows COM object: a table of functions first.
type comObject struct{ table *[32]uintptr }

func (o *comObject) call(method int, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(o.table[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hr
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

func comError(step string, hr uintptr) error {
	return fmt.Errorf("%s: error %#x", step, uint32(hr))
}

// sink is called by Windows before it deletes each item. It refuses unless
// Windows says that the item will go to the Recycle Bin.
type sink struct {
	table  *[sinkMethods]uintptr
	dryRun bool
	asked  bool
	flags  uint32
}

var sinkTable = sync.OnceValue(func() *[sinkMethods]uintptr {
	var t [sinkMethods]uintptr
	// ok makes a callback that takes n values and always agrees.
	ok := func(n int) uintptr {
		switch n {
		case 1:
			return syscall.NewCallback(func(*sink) uintptr { return hrOK })
		case 2:
			return syscall.NewCallback(func(*sink, uintptr) uintptr { return hrOK })
		case 3:
			return syscall.NewCallback(func(*sink, uintptr, uintptr) uintptr { return hrOK })
		case 4:
			return syscall.NewCallback(func(*sink, uintptr, uintptr, uintptr) uintptr { return hrOK })
		case 5:
			return syscall.NewCallback(func(*sink, uintptr, uintptr, uintptr, uintptr) uintptr { return hrOK })
		case 6:
			return syscall.NewCallback(func(*sink, uintptr, uintptr, uintptr, uintptr, uintptr) uintptr { return hrOK })
		}
		if n == 7 {
			return syscall.NewCallback(func(*sink, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr) uintptr { return hrOK })
		}
		return syscall.NewCallback(func(*sink, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr) uintptr { return hrOK })
	}
	t[0] = syscall.NewCallback(func(s *sink, iid *windows.GUID, out **sink) uintptr {
		if *iid == iidUnknown || *iid == iidProgressSink {
			*out = s
			return hrOK
		}
		*out = nil
		return hrNoInterface
	})
	// Go keeps the sink alive for as long as it is needed, so nothing is counted.
	one := syscall.NewCallback(func(*sink) uintptr { return 1 })
	t[1], t[2] = one, one
	t[3], t[4] = ok(1), ok(2)                 // Start and FinishOperations
	t[5], t[6] = ok(4), ok(6)                 // Pre and PostRenameItem
	t[7], t[8] = ok(5), ok(7)                 // Pre and PostMoveItem
	t[9], t[10] = ok(5), ok(7)                // Pre and PostCopyItem
	t[12] = ok(5)                             // PostDeleteItem
	t[13], t[14] = ok(4), ok(8)               // Pre and PostNewItem
	t[15] = ok(3)                             // UpdateProgress
	t[16], t[17], t[18] = ok(1), ok(1), ok(1) // timers
	t[sinkPreDelete] = syscall.NewCallback(func(s *sink, flags uintptr, _ uintptr) uintptr {
		s.asked, s.flags = true, uint32(flags)
		if s.dryRun || s.flags&tsfRecyclePossible == 0 {
			return hrAbort
		}
		return hrOK
	})
	return &t
})

// Fits returns an error if a file of this size can't go to the drive's Recycle
// Bin without anything being deleted permanently. Windows only says that it
// will recycle a file "if possible": a file that is too large is deleted, and a
// full bin loses its oldest items. So the limits are checked here first.
func (b ShellBin) Fits(path string, size int64) error {
	drive := path[:3]
	limits, err := winapi.RecycleBinLimits(drive)
	if err != nil {
		return err
	}
	if limits.Off {
		return errBinOff
	}
	if size > limits.Capacity {
		return errWouldDelete
	}
	now, err := b.Contents(drive)
	if err != nil {
		return err
	}
	if now.Size+size > limits.Capacity {
		return errNoRoom
	}
	return nil
}

// Recycle moves one file to the Recycle Bin. It returns an error if the file
// was not moved.
func (b ShellBin) Recycle(path string, size int64) error {
	if err := b.Fits(path, size); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return winapi.WithCOM(func() error {
		var op, item *comObject
		if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxAll,
			uintptr(unsafe.Pointer(&iidFileOperation)), uintptr(unsafe.Pointer(&op))); failed(hr) {
			return comError("start file operation", hr)
		}
		defer op.call(comRelease)
		if hr, _, _ := procItemFromPath.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item))); failed(hr) {
			return comError("find file", hr)
		}
		defer item.call(comRelease)
		if hr := op.call(opSetFlags, fofSilent|fofNoConfirmation|fofAllowUndo|fofNoErrorUI|fofWarnPermanent|fofxRecycle|fofxEarlyFailure); failed(hr) {
			return comError("set options", hr)
		}
		watcher := &sink{table: sinkTable(), dryRun: b.dryRun}
		var pin windows.Handle // cookie returned by Advise
		if hr := op.call(opAdvise, uintptr(unsafe.Pointer(watcher)), uintptr(unsafe.Pointer(&pin))); failed(hr) {
			return comError("watch operation", hr)
		}
		defer op.call(opUnadvise, uintptr(uint32(pin)))
		if hr := op.call(opDeleteItem, uintptr(unsafe.Pointer(item)), 0); failed(hr) {
			return comError("choose file", hr)
		}
		hr := op.call(opPerform)
		switch {
		case !watcher.asked:
			return comError("Windows refused before starting", hr)
		case watcher.flags&tsfRecyclePossible == 0:
			return errWouldDelete
		case watcher.dryRun:
			return errStopped
		case failed(hr):
			return comError("move to the Recycle Bin", hr)
		}
		return nil
	})
}

// BinContents describes what one drive's Recycle Bin holds.
type BinContents struct {
	Drive string // for example C:\
	Items int64
	Size  int64
}

// Bin can report on and empty a drive's Recycle Bin.
type Bin interface {
	Contents(drive string) (BinContents, error)
	Empty(drive string) error
}

// Contents reports what this user has in a drive's Recycle Bin.
func (ShellBin) Contents(drive string) (BinContents, error) {
	c := BinContents{Drive: drive}
	root, err := windows.UTF16PtrFromString(drive)
	if err != nil {
		return c, err
	}
	info := struct {
		Size        uint32
		_           uint32
		Bytes, Item int64
	}{Size: 24}
	if hr, _, _ := procQueryRecycleBin.Call(uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(&info))); failed(hr) {
		return c, comError("read the Recycle Bin", hr)
	}
	c.Items, c.Size = info.Item, info.Bytes
	return c, nil
}

// Empty permanently deletes everything this user has in a drive's Recycle Bin.
func (ShellBin) Empty(drive string) error {
	const noConfirmation, noProgress, noSound = 1, 2, 4
	root, err := windows.UTF16PtrFromString(drive)
	if err != nil {
		return err
	}
	return winapi.WithCOM(func() error {
		if hr, _, _ := procEmptyRecycleBin.Call(0, uintptr(unsafe.Pointer(root)), noConfirmation|noProgress|noSound); failed(hr) {
			return comError("empty the Recycle Bin", hr)
		}
		return nil
	})
}

// EmptyBin empties a drive's Recycle Bin, but only if it still holds exactly
// what the preview showed. Windows offers no way to check it item by item.
func EmptyBin(bin Bin, shown BinContents) Outcome {
	if p := segments(shown.Drive); len(p) != 1 || !isLocal(shown.Drive) {
		return skipped(reasonBadPath)
	}
	now, err := bin.Contents(shown.Drive)
	if err != nil {
		return skipped("Windows couldn't read the Recycle Bin.")
	}
	if now != shown {
		return skipped(fmt.Sprintf("The Recycle Bin changed after the preview and was not emptied. It now holds %d items (%.1f MB). Check again to continue.", now.Items, float64(now.Size)/(1<<20)))
	}
	if now.Items == 0 {
		return skipped("The Recycle Bin is already empty.")
	}
	if err := bin.Empty(shown.Drive); err != nil {
		return skipped("Windows couldn't empty the Recycle Bin. Try again, or empty it from the desktop.")
	}
	return Outcome{Done: true, Freed: shown.Size}
}
