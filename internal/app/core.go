package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"laytzpc-cleaner/internal/cleaner"
	"laytzpc-cleaner/internal/helper"
	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/rules"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/scanner"
	"laytzpc-cleaner/internal/settings"
	"laytzpc-cleaner/internal/winapi"
	builtin "laytzpc-cleaner/rules"
)

// Core holds what the services share.
type Core struct {
	host     Host
	data     string // the app's own folder
	settings *settings.Store
	log      *logger.Log
	guard    *safety.Guard
	tools    safety.Tools
	engine   *cleaner.Engine
	recycler safety.Recycler
	synced   func() []string // folders kept in sync with the cloud
	// startHelper shows the admin prompt and starts the helper. It is nil if
	// admin categories aren't offered.
	startHelper     func() (*helper.Client, error)
	adminCategories []cleaner.Category
	problem         error // set if nothing may be removed on this PC

	busy sync.Mutex // held while anything is being removed
}

// Parts are the pieces that tests replace.
type Parts struct {
	DataFolder string // the app's own settings and logs
	Recycler   safety.Recycler
	Bin        safety.Bin
	Helper     func() (*helper.Client, error)
	Locate     func(dataFolder string) (safety.Locations, error) // usually safety.ThisPC
}

// NewCore prepares the app. Scanning works even if cleanup can't be offered.
func NewCore(host Host, p Parts) *Core {
	c := &Core{host: host, data: p.DataFolder, settings: settings.NewStore(p.DataFolder), log: logger.New(filepath.Join(p.DataFolder, "logs")), recycler: p.Recycler, synced: winapi.SyncRoots}
	where, err := p.Locate(p.DataFolder)
	if err != nil {
		c.problem = errors.New("Windows didn't say where its own folders are, so cleaning is turned off. Scanning still works. Restart the PC and try again.")
		return c
	}
	c.guard = safety.NewGuard(where)
	c.tools = safety.Tools{Folder: where.Windows} // always there, and never a project
	all, problems := rules.Load(builtin.Files)
	for _, problem := range problems {
		_ = c.log.Note("", problem.Error())
	}
	var user []rules.Rule
	for _, r := range all {
		if !r.RequiresAdmin {
			user = append(user, r)
		}
	}
	c.startHelper = p.Helper
	c.adminCategories = cleaner.AdminCategories(all)
	c.engine = &cleaner.Engine{Rules: user, Guard: c.guard, Excludes: c.excludes, Getenv: os.Getenv,
		Running: winapi.RunningPrograms, Bin: p.Bin, Drives: fixedDrives, Log: c.log, Windows: winapi.WindowsFolder}
	return c
}

// Tidy removes the app's own leftovers: logs that are more than 30 days old, and
// an update that was already installed.
func (c *Core) Tidy() {
	_ = c.log.DeleteOld()
	safety.DeleteDownload(c.data)
}

func fixedDrives() (roots []string) {
	drives, _ := winapi.Drives()
	for _, d := range drives {
		if d.Ready && d.Kind == winapi.DriveFixed {
			roots = append(roots, d.Root)
		}
	}
	return roots
}

func (c *Core) excludes() ([]string, error) {
	v, err := c.settings.Load()
	return v.Excludes, err
}

var errDamagedSettings = errors.New("Your settings file can't be read, so this app doesn't know what you excluded. Nothing will be removed until you reset it in Settings.")

// deleter returns what checks and removes files right now.
func (c *Core) deleter() (*safety.Deleter, error) {
	if c.problem != nil {
		return nil, c.problem
	}
	excludes, err := c.excludes()
	if err != nil {
		return nil, errDamagedSettings
	}
	c.guard.ForgetFolders()
	return &safety.Deleter{Guard: c.guard, Excludes: safety.NewExcludes(excludes)}, nil
}

// blocked returns a function that says why a scanned file can't be recycled.
func (c *Core) blocked() func(scanner.File) string {
	d, err := c.deleter()
	return func(f scanner.File) string {
		switch {
		case err != nil:
			return err.Error()
		case f.OnlineOnly:
			return safety.SkipOnline
		}
		return d.CheckFile(filepath.Join(f.Folder, f.Name))
	}
}
