package safety

import (
	"path/filepath"
	"strings"
	"sync"

	"laytzpc-cleaner/internal/winapi"
)

// Locations are the places on this PC that need protection. Windows is asked
// for them; nothing assumes that Windows is on C:.
type Locations struct {
	Windows       string
	Everything    []string // never delete these or anything inside them
	FolderOnly    []string // never delete these, but items inside may be allowed
	UserProfiles  string   // the folder that holds every user's profile
	AppData       string   // this app's own files
	AppDataRoots  []string // where all apps keep their files; no projects are looked for here
	AppExecutable string
	ChromiumData  []string // "User Data" folders of Chrome and Edge
	FirefoxCaches []string // Firefox "Profiles" folders that hold caches
	OtherProfiles []string // browser profile folders without any cache
	TempFolder    string   // the default temp folder
}

// Names at the top of any drive that belong to Windows.
var rootNames = map[string]bool{
	"SYSTEM VOLUME INFORMATION": true, "$RECYCLE.BIN": true, "RECOVERY": true, "BOOT": true, "EFI": true,
	"$WINREAGENT": true, "$SYSRESET": true, "BOOTMGR": true, "BOOTNXT": true, "BOOTTGT": true, "DOCUMENTS AND SETTINGS": true,
}

var fileNames = map[string]string{
	"PAGEFILE.SYS": "Windows uses this file as extra memory.",
	"HIBERFIL.SYS": "Windows uses this file for hibernation and fast startup.",
	"SWAPFILE.SYS": "Windows uses this file as extra memory.",
}

// Reasons shown to the user when something is protected.
const (
	reasonWindows  = "This belongs to Windows."
	reasonProgram  = "This belongs to Windows or an installed program. Uninstall the program instead."
	reasonRoot     = "Whole drives can't be removed."
	reasonProfile  = "This is one of your main folders."
	reasonBrowser  = "This is part of a browser profile, which holds bookmarks, passwords and settings."
	reasonDatabase = "This belongs to a database. Removing it could destroy the data."
	reasonDisk     = "Virtual disks may hold all the files of Docker, WSL or a virtual machine."
	reasonOwn      = "This app needs this file."
	reasonBadPath  = "The location isn't clear, so it was left alone."
)

// approved lists the only folders inside protected ones that cleanup rules may
// empty. A rule file can't add to it.
type approved struct {
	base    []string
	pattern []string // "*" stands for one name, for example a browser profile
}

// Guard knows what must never be deleted.
type Guard struct {
	everything map[string][][]string // reason to folders
	folderOnly map[string][][]string
	profiles   []string
	appData    [][]string
	approved   []approved
	temp       string

	mu        sync.Mutex
	databases map[string]bool
}

// NewGuard prepares the protection lists.
func NewGuard(l Locations) *Guard {
	g := &Guard{everything: map[string][][]string{}, folderOnly: map[string][][]string{},
		databases: map[string]bool{}, profiles: segments(l.UserProfiles), temp: l.TempFolder}
	add := func(m map[string][][]string, reason string, paths ...string) {
		for _, p := range paths {
			if !isLocal(p) {
				continue
			}
			m[reason] = append(m[reason], segments(p))
			// Protect the real location too if the folder was moved with a link.
			if real, err := Resolve(p); err == nil && !Same(real, p) {
				m[reason] = append(m[reason], segments(real))
			}
		}
	}
	for _, root := range l.AppDataRoots {
		if isLocal(root) {
			g.appData = append(g.appData, segments(root))
		}
	}
	add(g.everything, reasonWindows, l.Windows)
	add(g.everything, reasonProgram, l.Everything...)
	add(g.everything, reasonOwn, l.AppData, l.AppExecutable)
	add(g.everything, reasonBrowser, l.ChromiumData...)
	add(g.everything, reasonBrowser, l.FirefoxCaches...)
	add(g.everything, reasonBrowser, l.OtherProfiles...)
	add(g.folderOnly, reasonProfile, l.UserProfiles)
	add(g.folderOnly, reasonProfile, l.FolderOnly...)

	approve := func(base string, patterns ...string) {
		if !isLocal(base) {
			return
		}
		bases := [][]string{segments(base)}
		if real, err := Resolve(base); err == nil && !Same(real, base) {
			bases = append(bases, segments(real))
		}
		for _, b := range bases {
			for _, p := range patterns {
				g.approved = append(g.approved, approved{b, segments(p)})
			}
		}
	}
	approve(l.Windows, `Temp`, `SoftwareDistribution\Download`)
	for _, base := range l.ChromiumData {
		approve(base, `*\Cache`, `*\Code Cache`, `*\GPUCache`)
	}
	for _, base := range l.FirefoxCaches {
		approve(base, `*\cache2`, `*\startupCache`)
	}
	return g
}

// isApproved reports whether path is strictly inside an approved folder.
func (g *Guard) isApproved(path []string) bool {
	for _, a := range g.approved {
		depth := len(a.base) + len(a.pattern)
		if len(path) <= depth || !contains(a.base, path) {
			continue
		}
		match := true
		for i, want := range a.pattern {
			if want != "*" && want != path[len(a.base)+i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// Check returns why a path must not be deleted, or "" if it isn't protected.
// The path must already be resolved. byRule is true for automatic cleanup, the
// only case where approved folders inside protected ones may be touched.
func (g *Guard) Check(path string, byRule bool) string {
	if !isLocal(path) {
		return reasonBadPath
	}
	p := segments(path)
	if len(p) <= 1 {
		return reasonRoot
	}
	for _, name := range p {
		if name == "" || name == ".." {
			return reasonBadPath
		}
	}
	if rootNames[p[1]] {
		return reasonWindows
	}
	last := p[len(p)-1]
	if reason, ok := fileNames[last]; ok {
		return reason
	}
	if strings.HasSuffix(last, ".VHDX") {
		return reasonDisk
	}
	if len(g.profiles) > 0 && contains(g.profiles, p) && len(p) <= len(g.profiles)+1 {
		return reasonProfile
	}
	for reason, folders := range g.folderOnly {
		for _, f := range folders {
			// Also refuse a folder that holds a protected one.
			if contains(p, f) {
				return reason
			}
		}
	}
	for reason, folders := range g.everything {
		for _, f := range folders {
			if contains(p, f) || (contains(f, p) && !(byRule && g.isApproved(p))) {
				return reason
			}
		}
	}
	if g.inDatabase(filepath.Dir(path)) {
		return reasonDatabase
	}
	return ""
}

// Files that only exist at the top of a database server's data folder.
var databaseMarkers = []string{"ibdata1", "mysql.ibd", "aria_log_control", "PG_VERSION", "WiredTiger", "master.mdf"}

// inDatabase reports whether a folder belongs to a database server, including
// Laragon's data folder. Answers are remembered, because files are checked one
// by one and share their parent folders.
func (g *Guard) inDatabase(dir string) bool {
	g.mu.Lock()
	known, ok := g.databases[dir]
	g.mu.Unlock()
	if ok {
		return known
	}
	found := false
	parent := filepath.Dir(dir)
	for _, name := range databaseMarkers {
		if winapi.Exists(filepath.Join(dir, name)) {
			found = true
			break
		}
	}
	if !found && strings.EqualFold(filepath.Base(dir), "data") {
		found = winapi.Exists(filepath.Join(parent, "laragon.exe"))
	}
	if !found && parent != dir {
		found = g.inDatabase(parent)
	}
	g.mu.Lock()
	g.databases[dir] = found
	g.mu.Unlock()
	return found
}

// ForgetFolders clears what was remembered about folders, so that a new
// cleanup looks at the drive again.
func (g *Guard) ForgetFolders() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.databases)
}

// CheckTemp returns why a resolved folder can't be cleaned as the temp folder,
// or "". TEMP can be set to anything, so its value is not trusted.
func (g *Guard) CheckTemp(path string) string {
	name := segments(path)
	if len(name) < 2 {
		return reasonRoot
	}
	recognized := name[len(name)-1] == "TEMP" || name[len(name)-1] == "TMP"
	if !recognized && (g.temp == "" || !Same(path, g.temp)) {
		return "Windows is set to use a temp folder this app doesn't recognize: " + path
	}
	return ""
}
