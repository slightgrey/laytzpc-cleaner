// Package logger keeps a local record of every cleanup.
package logger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"laytzpc-cleaner/internal/safety"
)

// KeepDays is how long logs are kept.
const KeepDays = 30

// Result says what happened to one item.
type Result string

const (
	Started   Result = "started"
	Deleted   Result = "deleted"
	Recycled  Result = "recycled"
	Emptied   Result = "emptied"
	Skipped   Result = "skipped"
	Finished  Result = "finished"
	Cancelled Result = "cancelled"
)

// Entry is one line of the log.
type Entry struct {
	Time     time.Time `json:"time"`
	Session  string    `json:"session"`
	Category string    `json:"category,omitempty"`
	Path     string    `json:"path,omitempty"`
	Size     int64     `json:"size"`
	Result   Result    `json:"result"`
	Reason   string    `json:"reason,omitempty"`
}

// Log writes to one file per day in a folder.
type Log struct{ folder string }

// New uses the given folder, which doesn't have to exist yet.
func New(folder string) *Log { return &Log{folder: folder} }

// Session is one cleanup. Its lines share a session name.
type Session struct {
	mu   sync.Mutex
	file *os.File
	name string
}

// Start opens the log for one cleanup. If it fails, the cleanup must not run.
func (l *Log) Start() (*Session, error) {
	if err := os.MkdirAll(l.folder, 0o755); err != nil {
		return nil, err
	}
	now := time.Now()
	f, err := os.OpenFile(filepath.Join(l.folder, safety.LogName(now)), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	s := &Session{file: f, name: now.Format("20060102-150405.000")}
	if err := s.Write(Entry{Result: Started}); err != nil {
		f.Close()
		return nil, err
	}
	return s, nil
}

// Write adds one line straight away, so that a crash can't lose it.
func (s *Session) Write(e Entry) error {
	e.Time, e.Session = time.Now(), s.name
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.file.Write(append(line, '\n'))
	return err
}

// Close ends the session.
func (s *Session) Close(cancelled bool) error {
	result := Finished
	if cancelled {
		result = Cancelled
	}
	err := s.Write(Entry{Result: result})
	if closeErr := s.file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// DeleteOld removes logs that are older than KeepDays.
func (l *Log) DeleteOld() error {
	if _, err := os.Stat(l.folder); err != nil {
		return nil // nothing was logged yet
	}
	return safety.DeleteOldLogs(l.folder, time.Now().AddDate(0, 0, -KeepDays))
}
