package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laytzpc-cleaner/internal/testutil"
)

// Rule 5, with the folder layout that pnpm and npm workspaces make.
func TestNodeModulesWithLinks(t *testing.T) {
	p := newPC(t)
	work := testutil.Folder(t, p.local, "work")
	shop := testutil.Folder(t, work, "shop")
	testutil.File(t, 10, shop, "package.json")
	source := testutil.File(t, cl, shop, "src", "main.js")
	modules := filepath.Join(shop, "node_modules")
	real := testutil.File(t, 2*cl, modules, ".pnpm", "lib@1.0.0", "node_modules", "lib", "index.js")
	testutil.Junction(t, filepath.Dir(real), filepath.Join(modules, "lib"))
	store := testutil.File(t, 4*cl, p.local, "store", "shared.js")
	testutil.HardLink(t, store, filepath.Join(modules, ".pnpm", "shared.js"))
	workspace := testutil.File(t, cl, work, "ui", "index.js")
	testutil.Junction(t, filepath.Dir(workspace), filepath.Join(modules, "ui"))
	other := testutil.Folder(t, work, "other")
	testutil.File(t, 10, other, "package.json")
	otherFile := testutil.File(t, cl, other, "node_modules", "x.js")

	preview, err := p.ScanModules(context.Background(), []Module{{"0", work, shop}, {"1", work, filepath.Join(work, "ui")}, {"2", work, other}}, new(Progress))
	if err != nil {
		t.Fatal(err)
	}
	found := preview.Found[0]
	if found.Files != 4 || found.Size != 6*cl || len(preview.Found[1].Notes) != 1 { // two files and two links
		t.Fatalf("got %d files, %d bytes, notes %v", found.Files, found.Size, preview.Found[1].Notes)
	}
	late := testutil.File(t, cl, modules, "late.js")
	r := p.clean(t, preview, "0")
	if r.Reports[0].Removed != 4 || r.Freed() != 2*cl || !testutil.Exists(late) {
		t.Fatalf("got %+v", r.Reports[0])
	}
	kept(t, source, store, workspace, otherFile, filepath.Join(shop, "package.json"))
	gone(t, real, filepath.Join(modules, "lib"), filepath.Join(modules, "ui"))
	if !strings.Contains(p.log(t), `"category":"node-modules"`) {
		t.Error("the log should use a clear category name")
	}

	// Without a late file, the folder itself goes too.
	if preview, err = p.ScanModules(context.Background(), []Module{{"0", work, shop}}, new(Progress)); err != nil {
		t.Fatal(err)
	}
	locked := testutil.File(t, cl, modules, "sub", "locked.exe")
	if preview, err = p.ScanModules(context.Background(), []Module{{"0", work, shop}}, new(Progress)); err != nil {
		t.Fatal(err)
	}
	unlock, err := os.Open(locked)
	if err != nil {
		t.Fatal(err)
	}
	if r := p.clean(t, preview, "0"); len(r.Reports[0].Skipped) != 1 {
		t.Fatalf("got %+v", r.Reports[0])
	}
	kept(t, locked)
	unlock.Close()
	if preview, err = p.ScanModules(context.Background(), []Module{{"0", work, shop}}, new(Progress)); err != nil {
		t.Fatal(err)
	}
	p.clean(t, preview, "0")
	gone(t, modules)
	kept(t, source)
}
