//go:build uitest

package main

import (
	"os"

	"laytzpc-cleaner/internal/app"
)

// This file is never part of a normal build. It lets a test script connect to
// the window and answer the folder picker.
func init() {
	hooks.host = testHost{}
	hooks.browserArgs = []string{"--remote-debugging-port=" + os.Getenv("LAYTZPC_UITEST_PORT")}
}

type testHost struct{ app.WailsHost }

func (testHost) ChooseFolder(string) (string, error) { return os.Getenv("LAYTZPC_UITEST_FOLDER"), nil }
