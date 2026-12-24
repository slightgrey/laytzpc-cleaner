package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"laytzpc-cleaner/internal/launch"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/settings"
	"laytzpc-cleaner/internal/update"
)

// UpdateService is what the UI can call to look for a new version. It never
// uses the network unless the user turned the update check on.
type UpdateService struct {
	core      *Core
	client    *update.Client
	install   func(path string, sum [32]byte) error
	installed bool

	busy  sync.Mutex
	mu    sync.Mutex
	found *update.Manifest
}

// NewUpdateService creates the service. install starts a checked installer.
func NewUpdateService(core *Core, client *update.Client, install func(path string, sum [32]byte) error, installed bool) *UpdateService {
	return &UpdateService{core: core, client: client, install: install, installed: installed}
}

// Updates is what the UI shows about updates.
type Updates struct {
	Possible  bool   `json:"possible"`  // this build can check for updates
	On        bool   `json:"on"`        // the user turned the check on
	Installed bool   `json:"installed"` // false for the portable version, which the user replaces by hand
	Found     string `json:"found"`     // a newer version, or ""
}

var (
	errUpdatesOff   = errors.New("The update check is off. Turn it on in Settings first.")
	errNoUpdate     = errors.New("Check for updates first.")
	errNotGenuine   = errors.New("That update isn't signed by the makers of this app, so it was refused. Nothing was installed. Try again later.")
	errNoConnection = errors.New("The app couldn't get the update information. Check your internet connection, then try again.")
	errStillBusy    = errors.New("Something is still being checked or removed. Wait until it's done, then try again.")
	errCheckBusy    = errors.New("The app is already checking or downloading. Wait until it's done.")
)

func (s *UpdateService) state(v settings.Settings) Updates {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := Updates{Possible: len(s.client.Key) > 0, On: v.Updates, Installed: s.installed}
	if u.On && s.found != nil {
		u.Found = s.found.Version
	}
	return u
}

// State returns what is known now. It doesn't use the network.
func (s *UpdateService) State() Updates {
	v, _ := s.core.settings.Load() // damaged settings count as off
	return s.state(v)
}

// Turn turns the check on or off.
func (s *UpdateService) Turn(on bool) (Updates, error) {
	v, err := s.core.settings.Change(func(v *settings.Settings) { v.Updates = on })
	if _, err := preferences(v, err); err != nil {
		return Updates{}, err
	}
	if err != nil {
		return Updates{}, errDamagedSettings
	}
	return s.state(v), nil
}

// allowed is checked before every use of the network.
func (s *UpdateService) allowed() (settings.Settings, error) {
	v, err := s.core.settings.Load()
	if err != nil || !v.Updates || len(s.client.Key) == 0 {
		return v, errUpdatesOff
	}
	return v, nil
}

// Check asks the releases page for a newer version.
func (s *UpdateService) Check() (Updates, error) {
	if !s.busy.TryLock() {
		return Updates{}, errCheckBusy
	}
	defer s.busy.Unlock()
	v, err := s.allowed()
	if err != nil {
		return Updates{}, err
	}
	found, err := s.client.Check(context.Background())
	if err != nil {
		return Updates{}, plainUpdate(err)
	}
	s.mu.Lock()
	s.found = found
	s.mu.Unlock()
	return s.state(v), nil
}

// Install downloads the version that was found, checks it, starts its installer
// and closes the app. The user still has to accept the admin prompt.
func (s *UpdateService) Install() error {
	if !s.busy.TryLock() {
		return errCheckBusy
	}
	defer s.busy.Unlock()
	if _, err := s.allowed(); err != nil {
		return err
	}
	s.mu.Lock()
	found := s.found
	s.mu.Unlock()
	if found == nil || !s.installed {
		return errNoUpdate
	}
	data, err := s.client.Download(context.Background(), *found)
	if err != nil {
		return plainUpdate(err)
	}
	// The installer replaces the app, so nothing else may be going on.
	if !s.core.busy.TryLock() {
		return errStillBusy
	}
	defer s.core.busy.Unlock()
	folder, name := filepath.Join(s.core.data, safety.DownloadFolder), update.SetupName(found.Version)
	if err := safety.ReplaceOwnFile(folder, name, data); err != nil {
		return errors.New("The update couldn't be saved. Check that your drive isn't full, then try again.")
	}
	switch err := s.install(filepath.Join(folder, name), found.Sum()); {
	case errors.Is(err, launch.ErrDeclined):
		return errors.New("The update wasn't installed, because the admin prompt was declined. You can try again.")
	case errors.Is(err, launch.ErrChanged):
		return errNotGenuine
	case err != nil:
		return errors.New("Windows couldn't start the installer. You can download the new version from the releases page instead.")
	}
	s.core.host.Quit()
	return nil
}

// OpenPage shows the releases page in the user's browser.
func (s *UpdateService) OpenPage() error {
	if launch.Releases.Open() != nil {
		return errors.New("Windows couldn't open your browser.")
	}
	return nil
}

func plainUpdate(err error) error {
	if errors.Is(err, update.ErrSignature) {
		return errNotGenuine
	}
	return errNoConnection
}
