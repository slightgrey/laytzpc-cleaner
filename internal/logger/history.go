package logger

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"laytzpc-cleaner/internal/safety"
)

// Past is one earlier cleanup, added up from its log lines.
type Past struct {
	Session string
	Start   time.Time
	End     Result // Finished, Cancelled, or "" if the log has no end
	Parts   []PastPart

	file          string
	done, skipped []int64 // where the lines are in the file
}

// PastPart is one category of an earlier cleanup.
type PastPart struct {
	Category  string
	Removed   int64 // files
	Freed     int64
	Moved     int64 // files that went to the Recycle Bin
	MovedSize int64
	Skipped   int64
	Ran       bool // an outside tool cleaned it, so there is no file count
}

// news is false for a folder that stays only because of a file inside it. The
// results screen leaves those out as well.
func (e Entry) news() bool { return e.Items > 0 || e.Reason != safety.SkipNotEmpty }

func (p *Past) add(e Entry, at int64) {
	switch e.Result {
	case Started, Note:
		return
	case Finished, Cancelled:
		p.End = e.Result
		return
	}
	i := slices.IndexFunc(p.Parts, func(c PastPart) bool { return c.Category == e.Category })
	if i < 0 {
		i = len(p.Parts)
		p.Parts = append(p.Parts, PastPart{Category: e.Category})
	}
	c := &p.Parts[i]
	switch e.Result {
	case Running:
		c.Ran = true
		return
	case Skipped:
		if e.news() {
			c.Skipped++
			p.skipped = append(p.skipped, at)
		}
		return
	case Recycled:
		c.Moved += e.Items
		c.MovedSize += e.Size
	case Ran:
		c.Freed += e.Freed
	default:
		c.Removed += e.Items
		c.Freed += e.Freed
	}
	p.done = append(p.done, at)
}

// Lines returns part of what a cleanup removed, or of what it left in place,
// and how many lines there are.
func (p *Past) Lines(skipped bool, offset, limit int) ([]Entry, int, error) {
	places := p.done
	if skipped {
		places = p.skipped
	}
	start := min(max(offset, 0), len(places))
	end := min(start+max(limit, 0), len(places))
	if start == end {
		return nil, len(places), nil
	}
	f, err := os.Open(p.file)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	list := make([]Entry, 0, end-start)
	r := bufio.NewReader(nil)
	for _, at := range places[start:end] {
		r.Reset(io.NewSectionReader(f, at, 1<<20))
		line, err := r.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, 0, err
		}
		var e Entry
		if err := json.Unmarshal(line, &e); err != nil || e.Session != p.Session {
			return nil, 0, errors.New("the log changed")
		}
		list = append(list, e)
	}
	return list, len(places), nil
}

// History returns every logged cleanup, newest first, and how many lines
// couldn't be read. It keeps places in the file rather than whole lines,
// because one cleanup can log hundreds of thousands of files.
func (l *Log) History() (list []*Past, unread int, err error) {
	files, err := os.ReadDir(l.folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	for _, file := range files {
		day, err := time.Parse(time.DateOnly, strings.TrimSuffix(file.Name(), ".jsonl"))
		if err != nil || file.Name() != safety.LogName(day) || !file.Type().IsRegular() {
			continue
		}
		some, bad, err := readDay(filepath.Join(l.folder, file.Name()))
		if err != nil {
			return nil, 0, err
		}
		list, unread = append(list, some...), unread+bad
	}
	slices.SortStableFunc(list, func(a, b *Past) int { return b.Start.Compare(a.Start) })
	return list, unread, nil
}

func readDay(path string) (list []*Past, unread int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	known := map[string]*Past{}
	r := bufio.NewReaderSize(f, 1<<16)
	for at := int64(0); ; {
		line, err := r.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, 0, err
		}
		var e Entry
		switch {
		case len(strings.TrimSpace(string(line))) == 0:
		case json.Unmarshal(line, &e) != nil:
			unread++
		case e.Session != "":
			p := known[e.Session]
			if p == nil {
				p = &Past{Session: e.Session, Start: e.Time, file: path}
				known[e.Session], list = p, append(list, p)
			}
			p.add(e, at)
		}
		at += int64(len(line))
		if err == io.EOF {
			return list, unread, nil
		}
	}
}
