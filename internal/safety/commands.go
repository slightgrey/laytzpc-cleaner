package safety

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// CommandID names a command on the fixed list.
type CommandID string

// Commands that clean. Nothing else can be run to remove anything.
const (
	CleanNPM           CommandID = "npm-cache"
	CleanComposer      CommandID = "composer-cache"
	CleanDockerBuilder CommandID = "docker-build-cache"
	CleanDockerImages  CommandID = "docker-images"
)

// Commands that only look. They find out what the ones above would affect.
const (
	AskNPMCache       CommandID = "ask-npm-cache"
	AskComposerCache  CommandID = "ask-composer-cache"
	AskComposerFiles  CommandID = "ask-composer-files"
	AskComposerRepo   CommandID = "ask-composer-repo"
	AskComposerVCS    CommandID = "ask-composer-vcs"
	AskDockerPlace    CommandID = "ask-docker-place"
	AskDockerUsage    CommandID = "ask-docker-usage"
	AskDockerDangling CommandID = "ask-docker-dangling"
)

type command struct {
	tool    string
	args    []string
	timeout time.Duration
}

const (
	askTime   = 20 * time.Second
	cleanTime = 15 * time.Minute
)

// commands is the whole list. Containers, volumes and "docker system prune"
// must never be added to it.
var commands = map[CommandID]command{
	CleanNPM:           {"npm", []string{"cache", "clean", "--force"}, cleanTime},
	CleanComposer:      {"composer", []string{"clear-cache"}, cleanTime},
	CleanDockerBuilder: {"docker", []string{"builder", "prune", "--force"}, cleanTime},
	CleanDockerImages:  {"docker", []string{"image", "prune", "--force"}, cleanTime},

	AskNPMCache:       {"npm", []string{"config", "get", "cache"}, askTime},
	AskComposerCache:  {"composer", []string{"config", "--global", "cache-dir", "--absolute"}, askTime},
	AskComposerFiles:  {"composer", []string{"config", "--global", "cache-files-dir", "--absolute"}, askTime},
	AskComposerRepo:   {"composer", []string{"config", "--global", "cache-repo-dir", "--absolute"}, askTime},
	AskComposerVCS:    {"composer", []string{"config", "--global", "cache-vcs-dir", "--absolute"}, askTime},
	AskDockerPlace:    {"docker", []string{"context", "inspect", "--format", "{{.Endpoints.docker.Host}}"}, askTime},
	AskDockerUsage:    {"docker", []string{"system", "df", "--format", "json"}, askTime},
	AskDockerDangling: {"docker", []string{"image", "ls", "--filter", "dangling=true", "--format", "json"}, askTime},
}

// The program file of each tool.
var toolFiles = map[string][]string{
	"npm":      {"npm.cmd"},
	"composer": {"composer.bat", "composer.cmd", "composer.exe"},
	"docker":   {"docker.exe"},
}

// Errors from running a command.
var (
	ErrUnknownCommand = errors.New("this command is not on the list")
	ErrToolMissing    = errors.New("the tool isn't installed")
	ErrToolTimeout    = errors.New("the tool took too long")
)

// Tools runs commands from the fixed list.
type Tools struct {
	// Folder is where commands start. It must not hold a project, because npm
	// and Composer read settings from the folder they start in.
	Folder string
}

// Text returns a command exactly as it runs, and the full path of its program.
func (t Tools) Text(id CommandID) (text, program string, err error) {
	c, ok := commands[id]
	if !ok {
		return "", "", ErrUnknownCommand
	}
	program, err = findTool(c.tool)
	return c.tool + " " + strings.Join(c.args, " "), program, err
}

// findTool looks through PATH. It only accepts full paths, so that a program in
// the current folder can never be picked.
func findTool(tool string) (string, error) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir = strings.Trim(dir, `"`)
		if !isLocal(dir) || strings.ContainsAny(dir, `%"`) { // cmd.exe would read these as commands
			continue
		}
		for _, name := range toolFiles[tool] {
			if path := filepath.Join(dir, name); isFile(path) {
				return path, nil
			}
		}
	}
	return "", ErrToolMissing
}

// Settings that keep the tools quiet and offline where they allow it, and that
// stop Docker from being pointed at another computer.
func toolEnvironment() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "DOCKER_HOST", "DOCKER_CONTEXT", "COMPOSER":
			continue
		}
		env = append(env, entry)
	}
	return append(env, "npm_config_update_notifier=false", "npm_config_audit=false", "npm_config_fund=false",
		"COMPOSER_DISABLE_NETWORK=1", "COMPOSER_NO_INTERACTION=1", "DOCKER_CLI_HINTS=false", "NO_COLOR=1")
}

// Run runs one command from the list and returns what it printed. If ctx ends
// or it takes too long, the command and everything it started is stopped.
func (t Tools) Run(ctx context.Context, id CommandID) (output string, err error) {
	c, ok := commands[id]
	if !ok {
		return "", ErrUnknownCommand
	}
	program, err := findTool(c.tool)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	job, err := newJob()
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(job) // also stops anything that is still running
	var out, problems bytes.Buffer
	cmd := exec.CommandContext(ctx, program, c.args...)
	attributes := &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if !strings.EqualFold(filepath.Ext(program), ".exe") {
		// Windows only runs batch files whose path has brackets or "&" when the
		// whole line is quoted like this. The arguments are fixed, see commands.
		system, err := windows.GetSystemDirectory()
		if err != nil {
			return "", err
		}
		cmd = exec.CommandContext(ctx, filepath.Join(system, "cmd.exe"))
		attributes.CmdLine = `cmd.exe /d /s /c ""` + program + `" ` + strings.Join(c.args, " ") + `"`
	}
	cmd.Dir, cmd.Env = t.Folder, toolEnvironment()
	cmd.Stdout, cmd.Stderr = &out, &problems
	cmd.SysProcAttr = attributes
	cmd.Cancel = func() error { return windows.TerminateJobObject(job, 1) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return "", err
	}
	if err := addToJob(job, uint32(cmd.Process.Pid)); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "", err
	}
	err = cmd.Wait()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out.String(), ErrToolTimeout
	}
	if err != nil {
		return out.String(), &ToolError{Message: firstLine(problems.String() + "\n" + out.String())}
	}
	return out.String(), nil
}

// ToolError is what a tool said when it failed.
type ToolError struct{ Message string }

func (e *ToolError) Error() string { return "the tool reported a problem: " + e.Message }

func firstLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			if len(line) > 300 {
				line = line[:300] + "…"
			}
			return line
		}
	}
	return "no details"
}

// newJob makes a group of processes that ends when the group is closed.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func addToJob(job windows.Handle, id uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, id)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil // it has already finished
		}
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(job, h)
}

// CheckCache returns why a tool must not be told to empty this folder, or "".
// The tools delete whatever folder their settings name, so an odd setting must
// not turn into the loss of other files.
func (d *Deleter) CheckCache(path string) string {
	if !filepath.IsAbs(path) || !isLocal(path) {
		return "Its cache folder isn't clear, so it was left alone."
	}
	real := path
	if winapi.Exists(path) {
		var err error
		if real, err = Resolve(path); err != nil {
			return explain(err)
		}
	}
	if reason := d.CheckFile(real); reason != "" {
		return "Its cache folder can't be emptied: " + real + ". " + reason
	}
	names := segments(real)
	for _, name := range names[max(1, len(names)-2):] {
		if strings.Contains(name, "CACHE") || strings.Contains(name, "COMPOSER") {
			return ""
		}
	}
	return "Its settings name an unusual cache folder, so it was left alone: " + real
}
