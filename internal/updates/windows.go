package updates

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"laytzpc-cleaner/internal/winapi"
)

// ThisPC guards the update cache of this PC.
func ThisPC() *Cache {
	return &Cache{Services: manager{}, Programs: winapi.RunningPrograms, RestartPending: restartPending, Wait: 30 * time.Second, Poll: 200 * time.Millisecond}
}

// restartPending looks for the keys that Windows creates when an update needs a
// restart to finish.
func restartPending() (bool, error) {
	for _, path := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`,
	} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if err == nil {
			key.Close()
			return true, nil
		}
		if !errors.Is(err, registry.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

// manager talks to the Windows service manager, asking for as few rights as
// possible.
type manager struct{}

func with(name string, access uint32, fn func(windows.Handle) error) error {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	s, err := windows.OpenService(m, n, access)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(s)
	return fn(s)
}

func (manager) State(name string) (State, error) {
	var status windows.SERVICE_STATUS
	err := with(name, windows.SERVICE_QUERY_STATUS, func(s windows.Handle) error { return windows.QueryServiceStatus(s, &status) })
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return Stopped, nil
	}
	switch status.CurrentState {
	case windows.SERVICE_STOPPED:
		return Stopped, err
	case windows.SERVICE_RUNNING:
		return Running, err
	}
	return Changing, err
}

func (manager) Stop(name string) error {
	var status windows.SERVICE_STATUS
	err := with(name, windows.SERVICE_STOP, func(s windows.Handle) error {
		return windows.ControlService(s, windows.SERVICE_CONTROL_STOP, &status)
	})
	if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return nil
	}
	return err
}

func (manager) Start(name string) error {
	err := with(name, windows.SERVICE_START, func(s windows.Handle) error { return windows.StartService(s, 0, nil) })
	if errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return nil
	}
	return err
}
