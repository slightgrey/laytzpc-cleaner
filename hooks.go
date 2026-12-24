package main

import (
	"laytzpc-cleaner/internal/app"
	"laytzpc-cleaner/internal/helper"
	"laytzpc-cleaner/internal/safety"
)

// hooks can be changed only by the uitest build, which automated UI tests use.
var hooks = struct {
	host        app.Host
	recycler    safety.Recycler
	bin         safety.Bin
	helper      func() (*helper.Client, error)
	locate      func(string) (safety.Locations, error)
	browserArgs []string
}{host: app.WailsHost{}, recycler: safety.ShellBin{}, bin: safety.ShellBin{}, helper: helper.Launch, locate: safety.ThisPC}
