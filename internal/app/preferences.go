package app

import (
	"errors"
	"slices"
	"strings"

	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/settings"
)

// SettingsService is what the UI can call to change settings.
type SettingsService struct{ core *Core }

// NewSettingsService creates the service.
func NewSettingsService(core *Core) *SettingsService { return &SettingsService{core: core} }

// Preferences are the user's choices, as shown in Settings.
type Preferences struct {
	Excludes []string `json:"excludes"`
	Damaged  bool     `json:"damaged"`  // the file can't be read and must be reset
	Welcomed bool     `json:"welcomed"` // the first-run screen was read
}

func preferences(v settings.Settings, err error) (Preferences, error) {
	switch {
	case errors.Is(err, settings.ErrDamaged):
		return Preferences{Excludes: []string{}, Damaged: true, Welcomed: true}, nil
	case err != nil:
		return Preferences{}, errors.New("Your settings couldn't be saved. Check that your drive isn't full, then try again.")
	}
	return Preferences{Excludes: append([]string{}, v.Excludes...), Welcomed: v.Welcomed}, nil
}

// Load returns the current settings.
func (s *SettingsService) Load() (Preferences, error) { return preferences(s.core.settings.Load()) }

// Welcome remembers that the user read the first-run screen.
func (s *SettingsService) Welcome() (Preferences, error) {
	return preferences(s.core.settings.Change(func(v *settings.Settings) { v.Welcomed = true }))
}

// Exclude asks the user for a file or folder and adds it to the exclude list.
func (s *SettingsService) Exclude(folder bool) (Preferences, error) {
	ask, title := s.core.host.ChooseFile, "Choose a file to never delete"
	if folder {
		ask, title = s.core.host.ChooseFolder, "Choose a folder to never delete"
	}
	path, err := ask(title)
	if err != nil {
		return Preferences{}, err
	}
	if path == "" {
		return s.Load()
	}
	real, err := safety.Resolve(path)
	if err != nil {
		return Preferences{}, errors.New("That can't be excluded. Choose a file or folder on this PC.")
	}
	return preferences(s.core.settings.Change(func(v *settings.Settings) {
		if !slices.ContainsFunc(v.Excludes, func(p string) bool { return strings.EqualFold(p, real) }) {
			v.Excludes = append(v.Excludes, real)
		}
	}))
}

// Include takes one path off the exclude list.
func (s *SettingsService) Include(path string) (Preferences, error) {
	return preferences(s.core.settings.Change(func(v *settings.Settings) {
		v.Excludes = slices.DeleteFunc(v.Excludes, func(p string) bool { return p == path })
	}))
}

// Reset replaces damaged settings with empty ones.
func (s *SettingsService) Reset() (Preferences, error) { return preferences(s.core.settings.Reset()) }
