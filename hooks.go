package main

import (
	"laytzpc-cleaner/internal/app"
	"laytzpc-cleaner/internal/safety"
)

// hooks can be changed only by the uitest build, which automated UI tests use.
var hooks = struct {
	host        app.Host
	recycler    safety.Recycler
	bin         safety.Bin
	browserArgs []string
}{host: app.WailsHost{}, recycler: safety.ShellBin{}, bin: safety.ShellBin{}}
