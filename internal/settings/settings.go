// Package settings stores the user's choices.
package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"laytzpc-cleaner/internal/safety"
)

const fileName = "settings.json"
const version = 1

// ErrDamaged means the settings can't be read. Cleanup must not run then,
// because the exclude list is unknown.
var ErrDamaged = errors.New("the settings file is damaged")

// Settings are the user's choices.
type Settings struct {
	Version  int      `json:"version"`
	Excludes []string `json:"excludes"` // files and folders that must never be deleted
	Projects []string `json:"projects"` // folders where node_modules and backups are looked for
	Welcomed bool     `json:"welcomed"` // the first-run screen was read
	Updates  bool     `json:"updates"`  // look for a new version when the app starts
}

func (s Settings) clone() Settings {
	s.Excludes, s.Projects = slices.Clone(s.Excludes), slices.Clone(s.Projects)
	return s
}

// Store reads and saves settings in one folder.
type Store struct {
	folder string
	mu     sync.Mutex
}

// NewStore uses the given folder, which doesn't have to exist yet.
func NewStore(folder string) *Store { return &Store{folder: folder} }

// Load reads the settings. If there are none yet, it returns empty ones.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *Store) load() (Settings, error) {
	data, err := os.ReadFile(filepath.Join(s.folder, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{Version: version}, nil
	}
	if err != nil {
		return Settings{}, errors.Join(ErrDamaged, err)
	}
	var v Settings
	if err := json.Unmarshal(data, &v); err != nil {
		return Settings{}, errors.Join(ErrDamaged, err)
	}
	if v.Version != version {
		return Settings{}, errors.Join(ErrDamaged, errors.New("unknown version"))
	}
	for _, path := range slices.Concat(v.Excludes, v.Projects) {
		if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) {
			return Settings{}, errors.Join(ErrDamaged, errors.New("a folder in it isn't valid"))
		}
	}
	return v, nil
}

// Change loads the settings, applies fn and saves the result.
func (s *Store) Change(fn func(*Settings)) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.load()
	if err != nil {
		return Settings{}, err
	}
	v = v.clone()
	fn(&v)
	return v, s.save(v)
}

// Reset replaces the settings with empty ones. It is the way out when the file
// is damaged.
func (s *Store) Reset() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := Settings{Version: version, Welcomed: true} // damaged settings mean that the app was used before
	return v, s.save(v)
}

func (s *Store) save(v Settings) error {
	v.Version = version
	if v.Excludes == nil {
		v.Excludes = []string{}
	}
	if v.Projects == nil {
		v.Projects = []string{}
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return safety.ReplaceOwnFile(s.folder, fileName, data)
}
