package main

import "laytzpc-cleaner/internal/app"

// hooks can be changed only by the uitest build, which automated UI tests use.
var hooks = struct {
	host        app.Host
	browserArgs []string
}{host: app.WailsHost{}}
