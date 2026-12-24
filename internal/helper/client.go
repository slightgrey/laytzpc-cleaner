package helper

import (
	"context"
	"errors"
	"io"
	"sync"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/safety"
)

// Errors that the app shows in its own words.
var (
	ErrDeclined  = errors.New("the admin prompt was declined")
	ErrMissing   = errors.New("the helper program is missing")
	ErrClosed    = errors.New("the helper has closed")
	ErrSnapshot  = errors.New("the snapshot is no longer valid")
	ErrRefused   = errors.New("the helper refused the request")
	ErrCancelled = errors.New("cancelled")
)

// Client is the app's side of the connection. It sends one request at a time.
type Client struct {
	wire
	work    sync.Mutex
	replies chan reply
	closed  chan struct{}
}

// NewClient starts using a connection to a helper.
func NewClient(conn io.ReadWriteCloser) *Client {
	c := &Client{wire: wire{conn: conn}, replies: make(chan reply), closed: make(chan struct{})}
	go func() {
		defer close(c.closed)
		defer conn.Close()
		for {
			var r reply
			if c.receive(&r, maxReply) != nil {
				return
			}
			c.replies <- r
		}
	}()
	return c
}

// Done is closed when the helper is gone.
func (c *Client) Done() <-chan struct{} { return c.closed }

// Close ends the helper.
func (c *Client) Close() {
	c.conn.Close()
	// Take any reply that is still waiting, so that the reader can finish.
	go func() {
		for {
			select {
			case <-c.replies:
			case <-c.closed:
				return
			}
		}
	}()
}

// ask sends a request and handles messages until the final answer.
func (c *Client) ask(ctx context.Context, r request, progress *cleaner.Progress, save func(logger.Entry) error) (reply, error) {
	c.work.Lock()
	defer c.work.Unlock()
	if err := c.send(r); err != nil {
		return reply{}, ErrClosed
	}
	cancel := ctx.Done()
	for {
		select {
		case <-c.closed:
			return reply{}, ErrClosed
		case <-cancel:
			cancel = nil
			_ = c.send(request{Kind: askCancel})
		case answer := <-c.replies:
			switch answer.Kind {
			case tellProgress:
				if progress != nil {
					progress.Items.Store(answer.Items)
					progress.Bytes.Store(answer.Bytes)
				}
			case tellEntry:
				saved := answer.Entry != nil && save != nil && save(*answer.Entry) == nil
				if err := c.send(request{Kind: askAck, Saved: saved}); err != nil {
					return reply{}, ErrClosed
				}
			case tellError:
				switch answer.Code {
				case codeSnapshot:
					return reply{}, ErrSnapshot
				case codeCancelled:
					return reply{}, ErrCancelled
				}
				return reply{}, ErrRefused
			default:
				return answer, nil
			}
		}
	}
}

// Scan asks the helper what can be cleaned.
func (c *Client) Scan(ctx context.Context, categories, excludes []string, progress *cleaner.Progress) (snapshot string, found []Found, err error) {
	answer, err := c.ask(ctx, request{Kind: askScan, Categories: categories, Excludes: excludes}, progress, nil)
	return answer.Snapshot, answer.Found, err
}

// Files returns one page of the files in a snapshot.
func (c *Client) Files(snapshot, category string, offset, limit int) (files []File, total int, err error) {
	answer, err := c.ask(context.Background(), request{Kind: askFiles, Snapshot: snapshot, Category: category, Offset: offset, Limit: limit}, nil, nil)
	return answer.Files, answer.Total, err
}

// Results is what a cleanup by the helper did.
type Results struct {
	Reports   []Report
	Skipped   map[string][]cleaner.Skipped // by category
	Cancelled bool
	Problem   string
}

// Clean removes what a snapshot lists. save must write each line to the log.
// If the helper disappears partway, the results so far come with an error.
func (c *Client) Clean(ctx context.Context, snapshot string, categories, excludes []string, progress *cleaner.Progress, save func(logger.Entry) error) (*Results, error) {
	out := &Results{Skipped: map[string][]cleaner.Skipped{}}
	soFar := map[string]*Report{}
	for _, id := range categories {
		soFar[id] = &Report{Category: id}
	}
	record := func(e logger.Entry) error {
		if r := soFar[e.Category]; r != nil && e.Result == logger.Deleted {
			r.Removed += e.Items
			r.Freed += e.Freed
		}
		if e.Result == logger.Skipped && e.Reason != safety.SkipNotEmpty {
			out.Skipped[e.Category] = append(out.Skipped[e.Category], cleaner.Skipped{Path: e.Path, Reason: e.Reason})
		}
		return save(e)
	}
	answer, err := c.ask(ctx, request{Kind: askClean, Snapshot: snapshot, Categories: categories, Excludes: excludes}, progress, record)
	if err != nil {
		for _, id := range categories {
			out.Reports = append(out.Reports, *soFar[id])
		}
		return out, err
	}
	out.Reports, out.Cancelled, out.Problem = answer.Reports, answer.Cancelled, answer.Problem
	return out, nil
}
