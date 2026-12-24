// Package logger keeps a local record of every cleanup.
package logger

import (
	"encoding/json"
	"errors"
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
	Running   Result = "running" // an outside tool was started
	Ran       Result = "ran"     // and it finished
	Skipped   Result = "skipped"
	Finished  Result = "finished"
	Cancelled Result = "cancelled"
	Note      Result = "note" // something was left out, outside any cleanup
)

// Entry is one line of the log.
type Entry struct {
	Time     time.Time `json:"time"`
	Session  string    `json:"session,omitempty"`
	Category string    `json:"category,omitempty"`
	Path     string    `json:"path,omitempty"`
	Size     int64     `json:"size"`
	Items    int64     `json:"items"` // files that this line stands for; 0 for a folder
	Freed    int64     `json:"freed"` // can be less than the size, such as for a file with two names
	Result   Result    `json:"result"`
	Reason   string    `json:"reason,omitempty"`
}

// Journal is where a cleanup is recorded. The admin helper has one that sends
// every line to the app.
type Journal interface {
	Start() (Record, error) // if it fails, the cleanup must not run
	Note(category, reason string) error
}

// Record is one cleanup in a journal.
type Record interface {
	Write(Entry) error
	Close(cancelled bool) error
}

// Log writes to one file per day in a folder.
type Log struct{ folder string }

// New uses the given folder, which doesn't have to exist yet.
func New(folder string) *Log { return &Log{folder: folder} }

func (l *Log) open(day time.Time) (*os.File, error) {
	if err := os.MkdirAll(l.folder, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(l.folder, safety.LogName(day)), os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	// If a crash cut off the last line, the next one must not join it.
	last := []byte{'\n'}
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		_, _ = f.ReadAt(last, info.Size()-1)
	}
	if last[0] != '\n' {
		if _, err := f.Write([]byte{'\n'}); err != nil {
			f.Close()
			return nil, err
		}
	}
	return f, nil
}

// Session is one cleanup. Its lines share a session name.
type Session struct {
	mu   sync.Mutex
	file *os.File
	name string
}

// Start opens the log for one cleanup. If it fails, the cleanup must not run.
func (l *Log) Start() (Record, error) {
	now := time.Now()
	f, err := l.open(now)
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

// Note writes one line that isn't part of a cleanup, such as a rule that was
// left out.
func (l *Log) Note(category, reason string) error {
	f, err := l.open(time.Now())
	if err != nil {
		return err
	}
	s := &Session{file: f}
	return errors.Join(s.Write(Entry{Category: category, Result: Note, Reason: reason}), f.Close())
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
