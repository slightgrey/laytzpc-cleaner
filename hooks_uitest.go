//go:build uitest

package main

import (
	"context"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"laytzpc-cleaner/internal/app"
	"laytzpc-cleaner/internal/helper"
	"laytzpc-cleaner/internal/safety"
)

// This file is never part of a normal build. It lets a test script connect to
// the window and answer the file pickers. Everything that cleanup rules can
// reach, and the Recycle Bin, is replaced by a pretend one in a test folder.
func init() {
	sandbox := os.Getenv("LAYTZPC_UITEST_SANDBOX")
	if !filepath.IsAbs(sandbox) || !strings.Contains(strings.ToLower(sandbox), `\temp\`) {
		log.Fatal("LAYTZPC_UITEST_SANDBOX must be a test folder inside the temp folder")
	}
	local := filepath.Join(sandbox, "Local")
	os.Setenv("LOCALAPPDATA", local)
	os.Setenv("TEMP", filepath.Join(local, "Temp"))
	os.Setenv("TMP", filepath.Join(local, "Temp"))
	hooks.host = testHost{}
	hooks.instance += ".uitest" // so that it can run next to the real app
	bin := safety.SandboxBin(filepath.Join(sandbox, "Bin"), sandbox)
	hooks.recycler, hooks.bin = bin, bin
	hooks.helper = func() (*helper.Client, error) { return pretendAdmin(sandbox) }
	// The test folder is inside AppData, where projects are normally refused.
	hooks.locate = func(data string) (safety.Locations, error) {
		l, err := safety.ThisPC(data)
		l.AppDataRoots, l.UserProfiles = nil, ""
		return l, err
	}
	os.Setenv("PATH", filepath.Join(sandbox, "Tools")) // no real tool can be found
	hooks.browserArgs = []string{"--remote-debugging-port=" + os.Getenv("LAYTZPC_UITEST_PORT")}
}

type testHost struct{ app.WailsHost }

func answer() (string, error) {
	data, err := os.ReadFile(os.Getenv("LAYTZPC_UITEST_ANSWER"))
	return strings.TrimSpace(string(data)), err
}

func (testHost) ChooseFolder(string) (string, error) { return answer() }
func (testHost) ChooseFile(string) (string, error)   { return answer() }

// pretendAdmin runs the helper inside this process, as a standard user, on a
// pretend Windows folder. The prompt counts as declined if there is a file
// named "decline".
func pretendAdmin(sandbox string) (*helper.Client, error) {
	if _, err := os.Stat(filepath.Join(sandbox, "decline")); err == nil {
		return nil, helper.ErrDeclined
	}
	engine, err := helper.NewEngine(func() (string, error) { return filepath.Join(sandbox, "Windows"), nil }, nil)
	if err != nil {
		return nil, err
	}
	app, other := net.Pipe()
	go helper.Serve(context.Background(), other, engine, helper.IdleLimit)
	return helper.NewClient(app), nil
}
