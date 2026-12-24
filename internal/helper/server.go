package helper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/rules"
	"laytzpc-cleaner/internal/safety"
	builtin "laytzpc-cleaner/rules"
)

// IdleLimit is how long the helper waits for the app before it closes.
const IdleLimit = 10 * time.Minute

const maxPage = 500

// patience is how long a hanging app is given before the helper closes.
var patience = time.Minute

// Fixed answers when a request is refused. None of them end the connection.
const (
	codeCategory  = "category"  // unknown or missing category
	codeSnapshot  = "snapshot"  // unknown, expired or used snapshot
	codeExcludes  = "excludes"  // the exclude list isn't clear
	codeCancelled = "cancelled" // stopped before anything was done
	codeFailed    = "failed"
)

// server answers one app.
type server struct {
	wire
	engine   *cleaner.Engine
	excludes []string
	idle     time.Duration

	patience time.Duration // how long the app may take to read or answer

	requests chan job
	acks     chan bool
	gone     context.Context // ends when the app is gone or breaks the rules
	leave    context.CancelFunc

	mu       sync.Mutex
	stopWork context.CancelFunc // stops the latest scan or cleanup

	id      string // the only valid snapshot, or ""
	preview *cleaner.Preview
}

// job is a request that the app can still cancel.
type job struct {
	request
	ctx context.Context
}

// Serve answers one app until it is done, idle or gone. It always closes the
// connection. ctx ends when the app's process does.
func Serve(ctx context.Context, conn io.ReadWriteCloser, engine *cleaner.Engine, idle time.Duration) {
	s := &server{wire: wire{conn: conn, patience: patience}, idle: idle, patience: patience, requests: make(chan job), acks: make(chan bool)}
	s.gone, s.leave = context.WithCancel(ctx)
	defer s.leave()
	defer conn.Close()
	own := *engine
	own.Excludes = func() ([]string, error) { return s.excludes, nil }
	own.Getenv = func(string) string { return "" } // never used here; see design
	own.Bin, own.Drives, own.Log = nil, nil, remoteLog{s}
	own.Rules = nil
	for _, r := range engine.Rules {
		if r.RequiresAdmin {
			own.Rules = append(own.Rules, r)
		}
	}
	s.engine = &own
	go s.listen()
	// Closing the connection also stops listen when the app's process ends.
	context.AfterFunc(s.gone, func() { conn.Close() })
	s.answerAll()
}

// listen passes requests on. Anything unexpected ends the connection.
func (s *server) listen() {
	defer s.leave()
	for {
		var r request
		if err := s.receive(&r, maxRequest); err != nil {
			return
		}
		switch r.Kind {
		case askCancel:
			s.mu.Lock()
			if s.stopWork != nil {
				s.stopWork()
			}
			s.mu.Unlock()
		case askAck:
			select {
			case s.acks <- r.Saved:
			case <-s.gone.Done():
				return
			}
		case askScan, askFiles, askClean:
			// Made here, so that a cancel right after the request can't be missed.
			ctx, cancel := context.WithCancel(s.gone)
			s.mu.Lock()
			s.stopWork = cancel
			s.mu.Unlock()
			select {
			case s.requests <- job{r, ctx}:
			case <-s.gone.Done():
				return
			}
		default:
			return
		}
	}
}

func (s *server) answerAll() {
	idle := time.NewTimer(s.idle)
	defer idle.Stop()
	for {
		select {
		case <-s.gone.Done():
			return
		case <-idle.C:
			return
		case r := <-s.requests:
			answer, last := s.answer(r)
			if s.send(answer) != nil || last {
				return
			}
			idle.Reset(s.idle)
		}
	}
}

func refuse(code string) reply { return reply{Kind: tellError, Code: code} }

// answer handles one request. last means that the helper's work is done.
func (s *server) answer(r job) (answer reply, last bool) {
	switch r.Kind {
	case askScan:
		return s.scan(r)
	case askFiles:
		return s.files(r.request), false
	default:
		return s.clean(r)
	}
}

// setExcludes accepts the exclude list only if every path is clear.
func (s *server) setExcludes(paths []string) bool {
	for _, p := range paths {
		if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) {
			return false
		}
	}
	s.excludes = paths
	return true
}

// work runs fn, which the app can cancel, and reports progress meanwhile.
func (s *server) work(ctx context.Context, fn func(context.Context, *cleaner.Progress)) {
	progress := new(cleaner.Progress)
	done := make(chan struct{})
	var ticker sync.WaitGroup
	ticker.Go(func() {
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				_ = s.send(reply{Kind: tellProgress, Items: progress.Items.Load(), Bytes: progress.Bytes.Load()})
			}
		}
	})
	fn(ctx, progress)
	close(done)
	ticker.Wait()
}

func (s *server) scan(r job) (answer reply, last bool) {
	s.id, s.preview = "", nil // an older snapshot stops working
	if len(r.Categories) == 0 {
		return refuse(codeCategory), false
	}
	if !s.setExcludes(r.Excludes) {
		return refuse(codeExcludes), false
	}
	var p *cleaner.Preview
	var err error
	s.work(r.ctx, func(ctx context.Context, progress *cleaner.Progress) {
		p, err = s.engine.Scan(ctx, r.Categories, progress)
	})
	switch {
	case errors.Is(err, context.Canceled):
		return refuse(codeCancelled), true
	case errors.Is(err, cleaner.ErrUnknownCategory):
		return refuse(codeCategory), false
	case err != nil:
		return refuse(codeFailed), false
	}
	var random [16]byte
	_, _ = rand.Read(random[:]) // never fails; see its documentation
	s.id, s.preview = hex.EncodeToString(random[:]), p
	answer = reply{Kind: tellFound, Snapshot: s.id}
	for _, f := range p.Found {
		answer.Found = append(answer.Found, Found{Category: f.Category.ID, Files: f.Files, Size: f.Size, Notes: f.Notes})
	}
	return answer, false
}

func (s *server) knows(snapshot string) bool { return snapshot != "" && snapshot == s.id }

func (s *server) files(r request) reply {
	if !s.knows(r.Snapshot) {
		return refuse(codeSnapshot)
	}
	f, ok := s.preview.Get(r.Category)
	if !ok {
		return refuse(codeCategory)
	}
	answer := reply{Kind: tellFiles, Total: f.Listed()}
	for _, file := range f.List(r.Offset, min(r.Limit, maxPage)) {
		answer.Files = append(answer.Files, File(file))
	}
	return answer
}

func (s *server) clean(r job) (answer reply, last bool) {
	if !s.knows(r.Snapshot) {
		return refuse(codeSnapshot), false
	}
	if !s.setExcludes(r.Excludes) {
		return refuse(codeExcludes), false
	}
	confirmed, err := s.preview.Confirm(r.Categories)
	if err != nil {
		return refuse(codeCategory), false
	}
	s.id, s.preview = "", nil // a snapshot works once
	var results *cleaner.Results
	s.work(r.ctx, func(ctx context.Context, progress *cleaner.Progress) {
		results, err = s.engine.Clean(ctx, confirmed, progress)
	})
	if err != nil {
		return refuse(codeFailed), true
	}
	answer = reply{Kind: tellDone, Cancelled: results.Cancelled, Problem: results.Problem}
	for _, c := range results.Reports {
		answer.Reports = append(answer.Reports, Report{Category: c.Category.ID, Removed: c.Removed, Freed: c.Freed})
	}
	return answer, true
}

// remoteLog sends every log line to the app and waits until it is saved. The
// helper never writes files itself: the log folder belongs to the user, so
// other programs could trick an admin program that writes there.
type remoteLog struct{ s *server }

func (l remoteLog) Start() (logger.Record, error) { return l, nil }
func (l remoteLog) Note(string, string) error     { return nil } // the app gets notes with the scan
func (l remoteLog) Close(bool) error              { return nil }

var errNotSaved = errors.New("the app didn't save the log line")

func (l remoteLog) Write(e logger.Entry) error {
	if err := l.s.send(reply{Kind: tellEntry, Entry: &e}); err != nil {
		return err
	}
	select {
	case saved := <-l.s.acks:
		if !saved {
			return errNotSaved
		}
		return nil
	case <-l.s.gone.Done():
		return errNotSaved
	case <-time.After(l.s.patience):
		l.s.leave() // the app hangs; don't keep services stopped for it
		return errNotSaved
	}
}

// NewEngine prepares the engine for the admin categories. It asks windowsFolder
// where Windows is and never looks at environment variables.
func NewEngine(windowsFolder func() (string, error), prepare map[string]cleaner.Preparation) (*cleaner.Engine, error) {
	where, err := safety.ThisPC("")
	if err != nil {
		return nil, err
	}
	if where.Windows, err = windowsFolder(); err != nil {
		return nil, err
	}
	all, problems := rules.Load(builtin.Files)
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return &cleaner.Engine{Rules: all, Guard: safety.NewGuard(where), Windows: windowsFolder, Prepare: prepare}, nil
}
