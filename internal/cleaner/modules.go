package cleaner

import (
	"context"
	"path/filepath"
	"time"

	"laytzpc-cleaner/internal/rules"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/winapi"
)

// NodeModules is the category name for node_modules folders in the log.
const NodeModules = "node-modules"

// Module is one node_modules folder that the user selected.
type Module struct {
	ID      string // used as the category ID in the preview
	Picked  string // the project folder that the user chose
	Project string // the folder that holds package.json and node_modules
}

// ScanModules lists every file in the selected node_modules folders. The
// result is confirmed and cleaned like any other preview.
func (e *Engine) ScanModules(ctx context.Context, modules []Module, progress *Progress) (*Preview, error) {
	d, err := e.deleter()
	if err != nil {
		return nil, err
	}
	p := &Preview{engine: e}
	for _, m := range modules {
		f := &Found{Log: NodeModules, Category: Category{ID: m.ID, Name: filepath.Join(m.Project, "node_modules"), Risk: rules.Review}}
		p.Found = append(p.Found, f)
		s, reason := e.Guard.NodeModules(m.Picked, m.Project)
		if reason != "" {
			f.Notes = append(f.Notes, reason)
			_ = e.Log.Note(NodeModules, f.Category.Name+": "+reason)
			continue
		}
		f.scopes = []scope{{s, &rules.Rule{ID: NodeModules, Risk: rules.Review}}}
		w := walker{ctx: ctx, found: f, deleter: d, mayContain: func(name string) bool { return s.Match(name, true) },
			now: time.Now(), progress: progress, buf: make([]byte, winapi.DirBufferSize), seen: map[[16]byte]bool{}}
		w.only(m.Project, "node_modules")
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// only walks one subfolder and adds the folder itself if it would be empty.
func (w *walker) only(folder, name string) {
	var item safety.Item
	err := winapi.ReadDir(folder, w.buf, func(e *winapi.DirEntry) bool {
		if e.IsDir() && !e.IsLink() && safety.Same(filepath.Join(folder, e.Name), filepath.Join(folder, name)) {
			item = safety.NewItem(folder, e)
			return false
		}
		return true
	})
	if err != nil || item.Path == "" {
		return
	}
	if w.walk(item.Path, name) && w.deleter.Allowed(item, w.found.scopes[w.scope].Scope) == "" {
		w.found.entries = append(w.found.entries, entry{item, w.scope})
	}
}
