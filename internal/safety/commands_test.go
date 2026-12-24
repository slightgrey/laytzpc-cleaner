package safety

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"laytzpc-cleaner/internal/testutil"
)

// fakeTools puts pretend tools first and only in PATH, so that no test can run
// a real one.
func fakeTools(t *testing.T, scripts map[string]string) Tools {
	t.Helper()
	dir := testutil.Dir(t)
	bin := testutil.Folder(t, dir, "my tools & more (x86)")
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("@echo off\r\n"+script+"\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", `relative;.;`+bin)
	return Tools{Folder: dir}
}

// Rule 3.
func TestOnlyListedCommandsRun(t *testing.T) {
	tools := fakeTools(t, map[string]string{"npm.cmd": "echo ran %*"})
	for _, id := range []CommandID{"", "npm", "npm cache clean --force", "docker system prune", "CLEAN", "npm-cache & calc"} {
		if _, err := tools.Run(context.Background(), id); !errors.Is(err, ErrUnknownCommand) {
			t.Errorf("%q: got %v", id, err)
		}
		if _, _, err := tools.Text(id); !errors.Is(err, ErrUnknownCommand) {
			t.Errorf("%q: got %v", id, err)
		}
	}
	out, err := tools.Run(context.Background(), CleanNPM)
	if err != nil || strings.TrimSpace(out) != "ran cache clean --force" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestCommandListIsExact(t *testing.T) {
	want := map[CommandID]string{CleanNPM: "npm cache clean --force", CleanComposer: "composer clear-cache",
		CleanDockerBuilder: "docker builder prune --force", CleanDockerImages: "docker image prune --force"}
	for id, c := range commands {
		text := c.tool + " " + strings.Join(c.args, " ")
		if !strings.HasPrefix(string(id), "ask-") {
			if want[id] != text {
				t.Errorf("%s runs %q", id, text)
			}
			delete(want, id)
			continue
		}
		for _, word := range []string{"prune", "clean", "clear", "rm", "remove", "delete", "unset"} {
			if slices.Contains(c.args, word) {
				t.Errorf("%s only looks, so it can't use %q", id, word)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("missing: %v", want)
	}
	for id, c := range commands {
		if c.tool == "docker" && (slices.Contains(c.args, "volume") || slices.Contains(c.args, "container") ||
			slices.Contains(c.args, "--all") || slices.Contains(c.args, "-a") || strings.Contains(strings.Join(c.args, " "), "system prune")) {
			t.Errorf("%s: %v must never be used", id, c.args)
		}
	}
}

func TestToolsThatFail(t *testing.T) {
	tools := fakeTools(t, map[string]string{
		"npm.cmd":      "echo npm error something broke 1>&2\r\nexit /b 3",
		"composer.bat": "ping -n 30 127.0.0.1 >nul",
	})
	var failed *ToolError
	if _, err := tools.Run(context.Background(), CleanNPM); !errors.As(err, &failed) || !strings.Contains(failed.Message, "something broke") {
		t.Errorf("got %v", err)
	}
	if _, err := tools.Run(context.Background(), AskDockerUsage); !errors.Is(err, ErrToolMissing) {
		t.Errorf("got %v", err)
	}
	t.Setenv("PATH", os.Getenv("PATH")+`;`+filepath.Join(os.Getenv("SystemRoot"), "System32")) // for ping
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := tools.Run(ctx, CleanComposer); err == nil {
		t.Error("a stopped tool should be an error")
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("stopping took %v", took)
	}
}

func TestDockerCannotBePointedElsewhere(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://other-pc:2375")
	t.Setenv("Docker_Context", "other-pc")
	for _, entry := range toolEnvironment() {
		if strings.Contains(entry, "other-pc") {
			t.Errorf("%s was passed on", entry)
		}
	}
}

func TestCacheFolderMustBeRecognized(t *testing.T) {
	home := testutil.Dir(t)
	d := &Deleter{Guard: NewGuard(Locations{FolderOnly: []string{home}, Everything: []string{testutil.Folder(t, home, "Programs")}}),
		Excludes: NewExcludes([]string{filepath.Join(home, "npm-cache", "mine")})}
	testutil.Folder(t, home, "npm-cache", "mine")
	testutil.Folder(t, home, "projects", "shop")
	for path, good := range map[string]bool{
		filepath.Join(home, "Composer"):          true,
		filepath.Join(home, "x", "cache", "vcs"): true,
		home:                                     false,
		`C:\`:                                    false,
		"":                                       false,
		"undefined":                              false,
		`\\server\cache`:                         false,
		filepath.Join(home, "projects", "shop"):  false,
		filepath.Join(home, "Programs", "cache"): false,
		filepath.Join(home, "npm-cache"):         false, // holds an excluded folder
	} {
		if reason := d.CheckCache(path); (reason == "") != good {
			t.Errorf("%q: got %q", path, reason)
		}
	}
}
