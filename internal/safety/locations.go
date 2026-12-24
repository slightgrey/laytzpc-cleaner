package safety

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/winapi"
)

// Browsers that keep profiles in local app data. Only Chrome and Edge have
// folders that may be cleaned; the others are listed so that they are protected.
var chromium = []string{`Google\Chrome\User Data`, `Microsoft\Edge\User Data`}
var otherLocal = []string{`Google\Chrome Beta\User Data`, `Google\Chrome Dev\User Data`, `Google\Chrome SxS\User Data`,
	`Microsoft\Edge Beta\User Data`, `Microsoft\Edge Dev\User Data`, `Microsoft\Edge SxS\User Data`, `Chromium\User Data`,
	`BraveSoftware\Brave-Browser\User Data`, `Vivaldi\User Data`, `Opera Software`}
var otherRoaming = []string{`Mozilla\Firefox`, `Opera Software`}

// ThisPC asks Windows where everything that needs protection is. dataFolder
// holds this app's own files.
func ThisPC(dataFolder string) (Locations, error) {
	var l Locations
	var err error
	if l.Windows, err = winapi.WindowsFolder(); err != nil || !isLocal(l.Windows) {
		return l, errors.Join(errors.New("Windows didn't say where its own folder is"), err)
	}
	folders := func(ids ...*windows.KNOWNFOLDERID) (list []string) {
		for _, id := range ids {
			if path := winapi.KnownFolder(id); path != "" {
				list = append(list, path)
			}
		}
		return list
	}
	l.UserProfiles = winapi.KnownFolder(windows.FOLDERID_UserProfiles)
	local, roaming := winapi.KnownFolder(windows.FOLDERID_LocalAppData), winapi.KnownFolder(windows.FOLDERID_RoamingAppData)
	if l.UserProfiles == "" || local == "" || roaming == "" {
		return l, errors.New("Windows didn't say where the user folders are")
	}
	l.Everything = folders(windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX64, windows.FOLDERID_ProgramFilesX86,
		windows.FOLDERID_ProgramData, windows.FOLDERID_UserProgramFiles)
	l.FolderOnly = folders(windows.FOLDERID_Profile, windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads,
		windows.FOLDERID_Pictures, windows.FOLDERID_Music, windows.FOLDERID_Videos, windows.FOLDERID_LocalAppData,
		windows.FOLDERID_LocalAppDataLow, windows.FOLDERID_RoamingAppData, windows.FOLDERID_OneDrive, windows.FOLDERID_Public,
		windows.FOLDERID_PublicDesktop)
	l.FolderOnly = append(l.FolderOnly, filepath.Dir(local))
	l.AppDataRoots = append(folders(windows.FOLDERID_LocalAppData, windows.FOLDERID_LocalAppDataLow, windows.FOLDERID_RoamingAppData), filepath.Dir(local))
	l.FolderOnly = append(l.FolderOnly, winapi.SyncRoots()...)
	l.AppData = dataFolder
	if exe, err := os.Executable(); err == nil {
		l.AppExecutable = exe
	}
	l.TempFolder = filepath.Join(local, "Temp")

	// Rules use the environment variable, so protect that place too if it differs.
	locals := []string{local}
	if env := os.Getenv("LOCALAPPDATA"); isLocal(env) && !Same(env, local) {
		locals = append(locals, env)
	}
	under := func(bases []string, names ...string) (list []string) {
		for _, base := range bases {
			for _, name := range names {
				list = append(list, filepath.Join(base, name))
			}
		}
		return list
	}
	l.ChromiumData = under(locals, chromium...)
	l.FirefoxCaches = under(locals, `Mozilla\Firefox\Profiles`)
	l.OtherProfiles = append(under(locals, otherLocal...), under([]string{roaming}, otherRoaming...)...)
	return l, nil
}
