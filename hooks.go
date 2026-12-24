package main

import (
	"laytzpc-cleaner/internal/app"
	"laytzpc-cleaner/internal/appinfo"
	"laytzpc-cleaner/internal/helper"
	"laytzpc-cleaner/internal/launch"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/update"
	"laytzpc-cleaner/internal/winapi"
)

// hooks can be changed only by the uitest build, which automated UI tests use.
var hooks = struct {
	host        app.Host
	recycler    safety.Recycler
	bin         safety.Bin
	helper      func() (*helper.Client, error)
	locate      func(string) (safety.Locations, error)
	browserArgs []string
	instance    string // only one app with this name can run
	hasWebView2 func() bool
	updates     func() *update.Client
	installed   func() bool
	install     func(path string, sum [32]byte) error
}{host: app.WailsHost{}, recycler: safety.ShellBin{}, bin: safety.ShellBin{}, helper: helper.Launch, locate: safety.ThisPC, instance: "app." + appinfo.ID,
	hasWebView2: winapi.HasWebView2, updates: update.NewClient, installed: installed, install: launch.Installer}
