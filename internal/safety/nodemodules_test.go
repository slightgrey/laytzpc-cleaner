package safety

import (
	"path/filepath"
	"testing"

	"laytzpc-cleaner/internal/testutil"
)

func project(t *testing.T, parts ...string) string {
	t.Helper()
	dir := testutil.Folder(t, parts...)
	testutil.File(t, 10, dir, "package.json")
	testutil.File(t, 10, dir, "node_modules", "a", "index.js")
	return dir
}

// Rule 1.
func TestWhereProjectsCanBe(t *testing.T) {
	if !NeverProjects("AppData") || !NeverProjects(".vscode-insiders") || !NeverProjects(".Cursor") || NeverProjects("vscode") {
		t.Error("wrong names")
	}
	g := NewGuard(Locations{UserProfiles: `X:\Users`, FolderOnly: []string{`X:\Users\me\Documents`}, AppDataRoots: []string{`X:\Moved\Roaming`},
		Everything: []string{`X:\Program Files`}, Windows: `X:\Windows`})
	for path, good := range map[string]bool{
		`X:\Projects\shop`:           true,
		`X:\Projects\resources`:      true,
		`X:\Users\me\Documents\code`: true,
		`X:\`:                        false,
		`X:\Users`:                   false,
		`X:\Users\me`:                false,
		`X:\Users\me\Documents`:      false,
		`X:\Program Files\Editor`:    false,
		`X:\Windows\Temp`:            false,
		`X:\Moved\Roaming\npm`:       false,
		`X:\Users\me\AppData\Local\Programs\code`:       false,
		`X:\Users\other\AppData\Roaming`:                false,
		`X:\Users\me\.vscode\extensions\pub.ext-1.0`:    false,
		`X:\Users\me\.cursor\extensions\pub.ext-1.0`:    false,
		`X:\Tools\Editor\resources\app`:                 false,
		`X:\Tools\Editor\resources\app\extensions\html`: false,
	} {
		if reason := g.CheckProject(path); (reason == "") != good {
			t.Errorf("%s: got %q", path, reason)
		}
	}
}

func TestInstalledAppsAndLaragon(t *testing.T) {
	root := testutil.Dir(t)
	app := testutil.Folder(t, root, "App")
	testutil.File(t, 1, app, "resources", "app.asar")
	node := testutil.Folder(t, root, "node-v22")
	testutil.File(t, 1, node, "node.exe")
	laragon := testutil.Folder(t, root, "laragon")
	testutil.File(t, 1, laragon, "laragon.exe")
	for _, bad := range []string{app, node} {
		if !InstalledApp(bad) {
			t.Errorf("%s is an app", bad)
		}
	}
	if InstalledApp(laragon) {
		t.Error("Laragon can be picked")
	}
}

// Rules 1 and 5.
func TestNodeModules(t *testing.T) {
	root := testutil.Dir(t)
	g := NewGuard(Locations{})
	picked := testutil.Folder(t, root, "work")
	shop := project(t, picked, "shop")
	bare := testutil.Folder(t, picked, "bare")
	testutil.File(t, 1, bare, "node_modules", "a.js")
	odd := testutil.Folder(t, picked, "odd")
	testutil.Folder(t, odd, "package.json") // a folder, not a file
	testutil.File(t, 1, odd, "node_modules", "a.js")
	linked := testutil.Folder(t, picked, "linked")
	testutil.File(t, 1, linked, "package.json")
	testutil.Junction(t, filepath.Join(shop, "node_modules"), filepath.Join(linked, "node_modules"))
	laragon := testutil.Folder(t, picked, "laragon")
	testutil.File(t, 1, laragon, "laragon.exe")
	site, tool := project(t, laragon, "www", "site"), project(t, laragon, "etc", "tool")
	app := project(t, picked, "app")
	testutil.File(t, 1, app, "resources", "app.asar")
	for path, good := range map[string]bool{
		shop: true, site: true, bare: false, odd: false, linked: false, tool: false, app: false, picked: false,
		project(t, root, "elsewhere"):                          false,
		project(t, picked, ".vscode", "extensions", "x"):       false,
		project(t, picked, "shop", "node_modules", "package"):  false,
		project(t, picked, "Tool", "node_modules", "x", "sub"): false,
	} {
		if _, reason := g.NodeModules(picked, path); (reason == "") != good {
			t.Errorf("%s: got %q", path, reason)
		}
	}
	scope, _ := g.NodeModules(picked, shop)
	for name, good := range map[string]bool{`node_modules`: true, `Node_Modules\a\index.js`: true, `package.json`: false, `src\node_modules\x`: false, ``: false} {
		if scope.Match(name, false) != good {
			t.Errorf("%q: wrong answer", name)
		}
	}
	d := &Deleter{Guard: g}
	manifest := look(t, filepath.Join(shop, "package.json"))
	wantSkip(t, d.Delete(manifest, scope), SkipOutside)

	// A link itself goes; its target stays.
	target := testutil.Folder(t, picked, "library")
	precious := testutil.File(t, 10, target, "index.js")
	link := filepath.Join(shop, "node_modules", "library")
	testutil.Junction(t, target, link)
	if got := d.Delete(look(t, link), scope); !got.Done {
		t.Fatalf("got %+v", got)
	}
	if testutil.Exists(link) || !testutil.Exists(precious) {
		t.Fatal("only the link should be gone")
	}
	// A real folder that turned into a link after the preview is left alone.
	item := look(t, filepath.Join(shop, "node_modules", "a", "index.js"))
	item.Link = true
	wantSkip(t, d.Delete(item, scope), SkipChanged)
}
