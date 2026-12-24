package developer

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/scanner"
	"laytzpc-cleaner/internal/winapi"
)

// Cache is something that only an outside tool can clean.
type Cache struct {
	ID    safety.CommandID
	Name  string
	About string
	size  func(context.Context, safety.Tools, *safety.Deleter) (size int64, problem string)
}

const dockerNote = " Windows may not show more free space, because Docker's virtual disk usually doesn't shrink by itself."

// Caches in the order they are shown.
var Caches = []Cache{
	{safety.CleanNPM, "npm cache", "Packages that npm downloaded before. npm downloads them again when a project needs them.", npmSize},
	{safety.CleanComposer, "Composer cache", "PHP packages that Composer downloaded before. Composer downloads them again when a project needs them.", composerSize},
	{safety.CleanDockerBuilder, "Docker build cache", "Saved steps from building images. The next build takes longer." + dockerNote, dockerBuildSize},
	{safety.CleanDockerImages, "Untagged Docker images", "Leftover images without a name, usually from older builds. Containers, volumes and named images are not touched." + dockerNote, dockerImagesSize},
}

// State is what a cache looks like now.
type State struct {
	Command string
	Program string
	Size    int64
	Problem string // why it can't be cleaned, or ""
}

// Look finds out how much a command would clean. It changes nothing.
func (c Cache) Look(ctx context.Context, tools safety.Tools, d *safety.Deleter) State {
	text, program, err := tools.Text(c.ID)
	s := State{Command: text, Program: program}
	if err != nil {
		s.Problem = explain(err)
		return s
	}
	s.Size, s.Problem = c.size(ctx, tools, d)
	return s
}

// Clean checks everything again and then runs the command.
func (c Cache) Clean(ctx context.Context, tools safety.Tools, d *safety.Deleter, log logger.Record) (freed int64, problem string) {
	before := c.Look(ctx, tools, d)
	line := logger.Entry{Category: string(c.ID), Path: before.Command, Size: before.Size}
	if before.Problem != "" {
		line.Result, line.Reason = logger.Skipped, before.Problem
		_ = log.Write(line) // nothing was changed
		return 0, before.Problem
	}
	line.Result = logger.Running
	if err := log.Write(line); err != nil {
		return 0, "The log couldn't be written, so nothing was cleaned. Check that your drive isn't full, then try again."
	}
	out, err := tools.Run(ctx, c.ID)
	if err != nil {
		problem = explain(err)
	}
	if text, ok := reclaimed(out); ok {
		freed = text
	} else if after := c.Look(context.WithoutCancel(ctx), tools, d); after.Problem == "" {
		freed = max(before.Size-after.Size, 0)
	}
	line.Result, line.Size, line.Freed, line.Reason = logger.Ran, freed, freed, problem
	if err := log.Write(line); err != nil && problem == "" {
		problem = "The result couldn't be written to the log."
	}
	return freed, problem
}

func explain(err error) string {
	var failed *safety.ToolError
	switch {
	case errors.Is(err, safety.ErrToolMissing):
		return "Not installed, or Windows can't find it."
	case errors.Is(err, safety.ErrToolTimeout):
		return "The tool took too long to answer, so it was stopped. Try again later."
	case errors.Is(err, context.Canceled):
		return "You cancelled it. Part of the cache may already be gone."
	case errors.As(err, &failed):
		return "The tool reported a problem: " + failed.Message
	}
	return "The tool couldn't be started: " + err.Error()
}

// ask runs a command that prints one folder, and checks that folder.
func askFolder(ctx context.Context, tools safety.Tools, d *safety.Deleter, id safety.CommandID) (folder, problem string) {
	out, err := tools.Run(ctx, id)
	if err != nil {
		return "", explain(err)
	}
	folder = filepath.FromSlash(strings.TrimSpace(out))
	return folder, d.CheckCache(folder)
}

func folderSize(ctx context.Context, folder string) (int64, string) {
	if !winapi.Exists(folder) {
		return 0, ""
	}
	r, err := new(scanner.Scan).Run(ctx, folder)
	if err != nil {
		return 0, "Its cache folder couldn't be read. Close programs that use it, then check again."
	}
	return r.TotalOnDisk(), ""
}

func npmSize(ctx context.Context, tools safety.Tools, d *safety.Deleter) (int64, string) {
	folder, problem := askFolder(ctx, tools, d, safety.AskNPMCache)
	if problem != "" {
		return 0, problem
	}
	return folderSize(ctx, filepath.Join(folder, "_cacache")) // the only part that npm empties
}

func composerSize(ctx context.Context, tools safety.Tools, d *safety.Deleter) (int64, string) {
	ids := []safety.CommandID{safety.AskComposerCache, safety.AskComposerFiles, safety.AskComposerRepo, safety.AskComposerVCS}
	folders, problems := make([]string, len(ids)), make([]string, len(ids))
	var all sync.WaitGroup
	for i, id := range ids {
		all.Go(func() { folders[i], problems[i] = askFolder(ctx, tools, d, id) })
	}
	all.Wait()
	var total int64
	for i, folder := range folders {
		if problems[i] != "" {
			return 0, problems[i]
		}
		if i > 0 && safety.Inside(folders[0], folder) {
			continue // already counted
		}
		size, problem := folderSize(ctx, folder)
		if problem != "" {
			return 0, problem
		}
		total += size
	}
	return total, ""
}

// dockerReady makes sure that Docker runs on this PC and not somewhere else.
func dockerReady(ctx context.Context, tools safety.Tools) string {
	place, err := tools.Run(ctx, safety.AskDockerPlace)
	if err != nil {
		return explain(err)
	}
	if !strings.HasPrefix(strings.TrimSpace(place), "npipe:////./pipe/") {
		return "Docker is connected to another computer. This app only cleans this PC."
	}
	return ""
}

func askDocker(ctx context.Context, tools safety.Tools, id safety.CommandID, row func([]byte) error) string {
	if problem := dockerReady(ctx, tools); problem != "" {
		return problem
	}
	out, err := tools.Run(ctx, id)
	var failed *safety.ToolError
	if errors.As(err, &failed) {
		return "Docker isn't running. Start Docker Desktop, then check again."
	}
	if err != nil {
		return explain(err)
	}
	for line := range strings.Lines(out) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if err := row([]byte(line)); err != nil {
			return "Docker's answer couldn't be read, so this was left alone. Update Docker Desktop, then check again."
		}
	}
	return ""
}

func dockerBuildSize(ctx context.Context, tools safety.Tools, _ *safety.Deleter) (size int64, problem string) {
	problem = askDocker(ctx, tools, safety.AskDockerUsage, func(line []byte) error {
		var row struct{ Type, Reclaimable string }
		if err := json.Unmarshal(line, &row); err != nil || row.Type != "Build Cache" {
			return err
		}
		n, err := dockerBytes(row.Reclaimable)
		size += n
		return err
	})
	return size, problem
}

// Usage is how much space one kind of Docker data takes.
type Usage struct {
	Name string
	Size int64
}

// DockerUsage lists what Docker stores, or nothing if Docker can't be asked.
func DockerUsage(ctx context.Context, tools safety.Tools) []Usage {
	var list []Usage
	problem := askDocker(ctx, tools, safety.AskDockerUsage, func(line []byte) error {
		var row struct{ Type, Size string }
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		n, err := dockerBytes(row.Size)
		list = append(list, Usage{row.Type, n})
		return err
	})
	if problem != "" {
		return nil
	}
	return list
}

func dockerImagesSize(ctx context.Context, tools safety.Tools, _ *safety.Deleter) (size int64, problem string) {
	problem = askDocker(ctx, tools, safety.AskDockerDangling, func(line []byte) error {
		var row struct{ Size string }
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		n, err := dockerBytes(row.Size)
		size += n
		return err
	})
	return size, problem
}

var (
	dockerSize     = regexp.MustCompile(`^([0-9.]+)\s*([kKMGT]?)B`)
	dockerReclaims = regexp.MustCompile(`(?m)^Total(?: reclaimed space)?:\s*(.+)$`)
	dockerUnits    = map[string]float64{"": 1, "K": 1e3, "M": 1e6, "G": 1e9, "T": 1e12}
)

// dockerBytes reads sizes like "1.2GB" or "2.498GB (94%)". Docker counts in
// thousands.
func dockerBytes(text string) (int64, error) {
	m := dockerSize.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0, errors.New("not a size: " + text)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	return int64(n * dockerUnits[strings.ToUpper(m[2])]), err
}

// reclaimed reads the total that Docker prints after cleaning.
func reclaimed(output string) (int64, bool) {
	m := dockerReclaims.FindStringSubmatch(output)
	if m == nil {
		return 0, false
	}
	n, err := dockerBytes(m[1])
	return n, err == nil
}
