// Package helper is the small program that runs as admin, and the app's side of
// the connection to it. See "Admin rights" in docs/safety-rules.md.
//
// No message from the app can name something to delete. The only paths it can
// send are the exclude list, which can only reduce what is deleted.
package helper

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"laytzpc-cleaner/internal/logger"
)

// Kinds of messages from the app.
const (
	askScan   = "scan"
	askFiles  = "files"
	askClean  = "clean"
	askAck    = "ack"
	askCancel = "cancel"
)

// request is a message from the app.
type request struct {
	Kind       string   `json:"kind"`
	Categories []string `json:"categories,omitempty"`
	Excludes   []string `json:"excludes,omitempty"`
	Snapshot   string   `json:"snapshot,omitempty"`
	Category   string   `json:"category,omitempty"`
	Offset     int      `json:"offset,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Saved      bool     `json:"saved,omitempty"`
}

// Kinds of messages from the helper.
const (
	tellProgress = "progress"
	tellFound    = "found"
	tellFiles    = "files"
	tellEntry    = "entry"
	tellDone     = "done"
	tellError    = "error"
)

// reply is a message from the helper.
type reply struct {
	Kind      string        `json:"kind"`
	Items     int64         `json:"items,omitempty"`
	Bytes     int64         `json:"bytes,omitempty"`
	Snapshot  string        `json:"snapshot,omitempty"`
	Found     []Found       `json:"found,omitempty"`
	Files     []File        `json:"files,omitempty"`
	Total     int           `json:"total,omitempty"`
	Entry     *logger.Entry `json:"entry,omitempty"`
	Reports   []Report      `json:"reports,omitempty"`
	Cancelled bool          `json:"cancelled,omitempty"`
	Problem   string        `json:"problem,omitempty"`
	Code      string        `json:"code,omitempty"`
}

// Found is what a scan found in one category.
type Found struct {
	Category string   `json:"category"`
	Files    int64    `json:"files"`
	Size     int64    `json:"size"`
	Notes    []string `json:"notes"`
}

// File is one line of the preview.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Report is what a cleanup did in one category.
type Report struct {
	Category string `json:"category"`
	Removed  int64  `json:"removed"`
	Freed    int64  `json:"freed"`
}

// Longest message that each side accepts.
const (
	maxRequest = 1 << 20
	maxReply   = 32 << 20
)

var errBadMessage = errors.New("the message isn't valid")

// wire sends and receives messages: a length, then JSON.
type wire struct {
	conn     io.ReadWriteCloser
	mu       sync.Mutex
	patience time.Duration // longest time to wait for the other side to read, or 0
}

func (w *wire) send(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if d, ok := w.conn.(interface{ SetWriteDeadline(time.Time) error }); ok && w.patience > 0 {
		if err := d.SetWriteDeadline(time.Now().Add(w.patience)); err != nil {
			return err
		}
	}
	_, err = w.conn.Write(append(binary.LittleEndian.AppendUint32(nil, uint32(len(data))), data...))
	return err
}

func (w *wire) receive(into any, limit uint32) error {
	var size uint32
	if err := binary.Read(w.conn, binary.LittleEndian, &size); err != nil {
		return err
	}
	if size > limit {
		return errBadMessage
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(w.conn, data); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return errors.Join(errBadMessage, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return errBadMessage
	}
	return nil
}
