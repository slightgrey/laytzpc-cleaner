package safety

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// Folders where code editors keep themselves and their extensions. These have
// the same layout as a project, and break if their node_modules is removed.
var editorFolders = []string{".VSCODE", ".CURSOR", ".WINDSURF", ".TRAE", ".KIRO", ".ANTIGRAVITY", ".ZED", ".VOID"}

func isEditorFolder(name string) bool {
	for _, editor := range editorFolders {
		if name == editor || strings.HasPrefix(name, editor+"-") {
			return true
		}
	}
	return false
}

const (
	reasonAppData   = "This is where apps keep their own files, so nothing in it is offered here."
	reasonEditor    = "This belongs to a code editor or its extensions."
	reasonInstalled = "This belongs to an installed app."
	reasonLaragon   = "This belongs to Laragon itself. Pick its www folder, or a project inside it."
)

// CheckProject returns why a real folder can't be picked as a project folder,
// or "" if it can. Everything inside it is checked again later.
func (g *Guard) CheckProject(path string) string {
	if reason := g.Check(path, false); reason != "" {
		return reason
	}
	return g.outsideProjects(path)
}

// outsideProjects says why a folder can't hold the user's projects, based on
// where it is and what is next to it and its parents.
func (g *Guard) outsideProjects(path string) string {
	names := segments(path)
	for _, root := range g.appData {
		if contains(root, names) {
			return reasonAppData
		}
	}
	// The same folder of other users.
	if n := len(g.profiles); n > 0 && contains(g.profiles, names) && len(names) > n+1 && names[n+1] == "APPDATA" {
		return reasonAppData
	}
	for i, name := range names {
		switch {
		case isEditorFolder(name):
			return reasonEditor
		case name == "RESOURCES" && i+1 < len(names) && names[i+1] == "APP":
			return reasonInstalled
		}
	}
	for dir := path; ; dir = filepath.Dir(dir) {
		if InstalledApp(dir) {
			return reasonInstalled
		}
		// Laragon's own programs are next to the projects in its www folder.
		if winapi.Exists(filepath.Join(dir, "laragon.exe")) && !Same(dir, path) && !contains(segments(filepath.Join(dir, "www")), names) {
			return reasonLaragon
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

// NeverProjects reports whether a folder with this name can't hold projects.
func NeverProjects(name string) bool {
	name = strings.ToUpper(name)
	return name == "APPDATA" || isEditorFolder(name)
}

// InstalledApp recognizes the folder of an installed or packaged app.
func InstalledApp(dir string) bool {
	for _, name := range []string{`resources\app`, `resources\app.asar`, "unins000.exe", "node.exe"} {
		if winapi.Exists(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

// NodeModules returns the scope for removing a project's node_modules folder,
// or a reason not to. project must be real and inside picked, a folder that the
// user chose. This is the one addition to the built-in rules.
func (g *Guard) NodeModules(picked, project string) (Scope, string) {
	if !Inside(picked, project) && !Same(picked, project) {
		return Scope{}, SkipOutside
	}
	if reason := g.CheckProject(picked); reason != "" {
		return Scope{}, reason
	}
	if reason := g.outsideProjects(project); reason != "" {
		return Scope{}, reason
	}
	folder := filepath.Join(project, "node_modules")
	if reason := g.Check(folder, false); reason != "" {
		return Scope{}, reason
	}
	for _, name := range segments(project) {
		if name == "NODE_MODULES" {
			return Scope{}, "This is part of another package."
		}
	}
	if !isFile(filepath.Join(project, "package.json")) {
		return Scope{}, "There is no package.json next to it, so it can't be installed again."
	}
	real, err := Resolve(folder)
	if err != nil {
		return Scope{}, explain(err)
	}
	if !Same(real, folder) {
		return Scope{}, SkipLink
	}
	return Scope{Base: project, links: true, Match: func(relative string, _ bool) bool {
		names := segments(relative)
		return len(names) > 0 && names[0] == "NODE_MODULES"
	}}, ""
}

func isFile(path string) bool {
	name, err := windows.UTF16PtrFromString(winapi.ExtendedPath(path))
	if err != nil {
		return false
	}
	attributes, err := windows.GetFileAttributes(name)
	return err == nil && attributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0
}
