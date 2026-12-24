package helper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const pipePrefix = `\\.\pipe\laytzpc-cleaner-`

var pipeName = regexp.MustCompile(`^\\\\\.\\pipe\\laytzpc-cleaner-[0-9a-f]{32}$`)

var errTimeout = errors.New("the helper didn't connect in time")

// listener is a private pipe that waits for one helper.
type listener struct {
	name string
	pipe windows.Handle
}

// listen creates a pipe that only this user and administrators can open.
func listen() (*listener, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("D:P(A;;GRGW;;;%s)(A;;GRGW;;;BA)", user.User.Sid))
	if err != nil {
		return nil, err
	}
	var random [16]byte
	_, _ = rand.Read(random[:]) // never fails; see its documentation
	l := &listener{name: pipePrefix + hex.EncodeToString(random[:])}
	name, err := windows.UTF16PtrFromString(l.name)
	if err != nil {
		return nil, err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	// First instance: fails if any other program already uses this name.
	l.pipe, err = windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 1<<16, 1<<16, 0, &sa)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (l *listener) close() { windows.CloseHandle(l.pipe) }

// accept waits until the given process connects. Any other program that tries
// is disconnected. It stops early if the process ends.
func (l *listener) accept(process windows.Handle, timeout time.Duration) (*os.File, error) {
	want, err := windows.GetProcessId(process)
	if err != nil {
		return nil, err
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(event)
	limit := time.Now().Add(timeout)
	for {
		if err := l.waitForClient(event, process, limit); err != nil {
			return nil, err
		}
		var got uint32
		if err := windows.GetNamedPipeClientProcessId(l.pipe, &got); err == nil && got == want {
			return os.NewFile(uintptr(l.pipe), l.name), nil
		}
		if err := windows.DisconnectNamedPipe(l.pipe); err != nil {
			return nil, err
		}
	}
}

func (l *listener) waitForClient(event, process windows.Handle, limit time.Time) error {
	if err := windows.ResetEvent(event); err != nil {
		return err
	}
	o := &windows.Overlapped{HEvent: event}
	err := windows.ConnectNamedPipe(l.pipe, o)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED):
		return nil
	case !errors.Is(err, windows.ERROR_IO_PENDING):
		return err
	}
	wait := uint32(max(time.Until(limit), 0) / time.Millisecond)
	which, err := windows.WaitForMultipleObjects([]windows.Handle{event, process}, false, wait)
	var n uint32
	if err == nil && which == windows.WAIT_OBJECT_0 {
		return windows.GetOverlappedResult(l.pipe, o, &n, false)
	}
	// Windows must be done with o before this function returns.
	_ = windows.CancelIoEx(l.pipe, o)
	_ = windows.GetOverlappedResult(l.pipe, o, &n, true)
	if which == windows.WAIT_OBJECT_0+1 {
		return ErrClosed
	}
	return errors.Join(errTimeout, err)
}

// dial connects to the app's pipe and checks which process owns it.
func dial(name string, owner uint32) (*os.File, error) {
	if !pipeName.MatchString(name) {
		return nil, errors.New("not a pipe of this app")
	}
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	// Anonymous: the app's side can't act with this program's admin rights.
	pipe, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
	if err != nil {
		return nil, err
	}
	var got uint32
	if err := windows.GetNamedPipeServerProcessId(pipe, &got); err != nil || got != owner {
		windows.CloseHandle(pipe)
		return nil, errors.Join(errors.New("the pipe belongs to another program"), err)
	}
	return os.NewFile(uintptr(pipe), name), nil
}

// untilExit returns a context that ends when a process does.
func untilExit(process windows.Handle) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		_, _ = windows.WaitForSingleObject(process, windows.INFINITE)
		cancel()
	}()
	return ctx
}
