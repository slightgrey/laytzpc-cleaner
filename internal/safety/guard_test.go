package safety

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/testutil"
)

func pretend() Locations {
	return Locations{
		Windows:       `D:\Windows`, // on purpose not C:
		Everything:    []string{`D:\Program Files`, `D:\Program Files (x86)`, `D:\ProgramData`},
		UserProfiles:  `D:\Users`,
		FolderOnly:    []string{`D:\Users\Me\Desktop`, `E:\My Documents`, `D:\Users\Me\AppData`, `D:\Users\Me\AppData\Local`, `D:\Users\Me\OneDrive`},
		AppData:       `D:\Users\Me\AppData\Local\LaytzPC Cleaner`,
		AppExecutable: `D:\Users\Me\Downloads\laytzpc-cleaner.exe`,
		ChromiumData:  []string{`D:\Users\Me\AppData\Local\Google\Chrome\User Data`},
		FirefoxCaches: []string{`D:\Users\Me\AppData\Local\Mozilla\Firefox\Profiles`},
		OtherProfiles: []string{`D:\Users\Me\AppData\Roaming\Mozilla\Firefox`},
		TempFolder:    `D:\Users\Me\AppData\Local\Temp`,
	}
}

// Rules 2 and 4.
func TestProtectedPaths(t *testing.T) {
	g := NewGuard(pretend())
	const chrome = `D:\Users\Me\AppData\Local\Google\Chrome\User Data`
	for _, tc := range []struct {
		path         string
		user, byRule bool // true when deleting is refused
	}{
		{`D:\`, true, true},
		{`Z:\`, true, true},
		{`D:\Windows`, true, true},
		{`D:\Windows\System32\x.dll`, true, true},
		{`d:\WINDOWS.\system32\x.dll`, true, true},
		{`D:\Windows \x`, true, true},
		{`D:\Windows2\x`, false, false},
		{`D:\Windows\Temp`, true, true},
		{`D:\Windows\Temp\x.tmp`, true, false},
		{`D:\Windows\Temp2\x.tmp`, true, true},
		{`D:\Windows\SoftwareDistribution\Download\x`, true, false},
		{`D:\Windows\SoftwareDistribution\DataStore\x`, true, true},
		{`D:\Program Files\App\x`, true, true},
		{`D:\Program Files (x86)\App\x`, true, true},
		{`D:\ProgramData\x`, true, true},
		{`D:\Users`, true, true},
		{`D:\Users\Someone Else`, true, true},
		{`D:\Users\Me\Desktop`, true, true},
		{`D:\Users\Me\Desktop\movie.mp4`, false, false},
		{`E:\My Documents`, true, true},
		{`E:\My Documents\old.zip`, false, false},
		{`D:\Users\Me\AppData\Local`, true, true},
		{`D:\Users\Me\AppData\Local\Temp\x.tmp`, false, false},
		{`D:\Users\Me\AppData\Local\LaytzPC Cleaner\settings.json`, true, true},
		{`D:\Users\Me\Downloads\laytzpc-cleaner.exe`, true, true},
		{`D:\Users\Me\Downloads\other.exe`, false, false},
		{chrome + `\Default\Cookies`, true, true},
		{chrome + `\Default\Cache`, true, true},
		{chrome + `\Default\Cache\Cache_Data\f_1`, true, false},
		{chrome + `\Profile 3\Code Cache\js\x`, true, false},
		{chrome + `\Default\Service Worker\CacheStorage\x`, true, true},
		{chrome + `\Default\IndexedDB\Cache\x`, true, true},
		{chrome + `\Cache\x`, true, true},
		{`D:\Users\Me\AppData\Local\Mozilla\Firefox\Profiles\ab.default\cache2\entries\x`, true, false},
		{`D:\Users\Me\AppData\Roaming\Mozilla\Firefox\Profiles\ab.default\logins.json`, true, true},
		{`E:\System Volume Information\x`, true, true},
		{`E:\$RECYCLE.BIN\x`, true, true},
		{`E:\Recovery\x`, true, true},
		{`D:\pagefile.sys`, true, true},
		{`E:\PageFile.sys`, true, true},
		{`D:\hiberfil.sys`, true, true},
		{`D:\swapfile.sys`, true, true},
		{`D:\Users\Me\AppData\Local\Docker\wsl\disk\docker_data.vhdx`, true, true},
		{`C:\WSL\Ubuntu\ext4.vhdx`, true, true},
		{``, true, true},
		{`Temp\x`, true, true},
		{`\\server\share\x`, true, true},
		{`D:\Temp\x.txt:hidden`, true, true},
		{`D:\Temp\..\Windows\x`, true, true},
	} {
		if got := g.Check(tc.path, false) != ""; got != tc.user {
			t.Errorf("chosen by the user, %q: refused is %v, want %v", tc.path, got, tc.user)
		}
		if got := g.Check(tc.path, true) != ""; got != tc.byRule {
			t.Errorf("automatic, %q: refused is %v, want %v", tc.path, got, tc.byRule)
		}
	}
}

func TestDatabaseFolders(t *testing.T) {
	root := testutil.Dir(t)
	g := NewGuard(Locations{})
	testutil.File(t, 1, root, "mysql", "ibdata1")
	testutil.File(t, 1, root, "pg", "PG_VERSION")
	testutil.File(t, 1, root, "laragon", "laragon.exe")
	for _, tc := range []struct {
		parts  []string
		refuse bool
	}{
		{[]string{"mysql", "shop", "orders.ibd"}, true},
		{[]string{"pg", "base", "1", "2"}, true},
		{[]string{"laragon", "data", "mysql-8", "shop", "orders.ibd"}, true},
		{[]string{"laragon", "www", "site", "backup.sql"}, false},
		{[]string{"other", "data", "x.bin"}, false},
	} {
		path := testutil.File(t, 1, append([]string{root}, tc.parts...)...)
		if got := g.Check(path, false); (got == reasonDatabase) != tc.refuse {
			t.Errorf("%v: got %q", tc.parts, got)
		}
	}
}

// Rule 4: other spellings of the same place resolve to one real path.
func TestResolve(t *testing.T) {
	root := testutil.Dir(t)
	target := testutil.Folder(t, root, "A Rather Long Folder Name")
	file := testutil.File(t, 1, target, "file.txt")
	link := filepath.Join(root, "link")
	testutil.Junction(t, target, link)
	spellings := map[string]string{
		"dot dot": filepath.Join(root, "x") + `\..\A Rather Long Folder Name\file.txt`,
		"link":    link + `\file.txt`,
		"slashes": filepath.ToSlash(file),
		"case":    `\\?\` + root + `\A RATHER LONG FOLDER NAME\FILE.TXT`,
	}
	if short := shortName(t, target); short != target {
		spellings["short name"] = short + `\file.txt`
	} else {
		t.Log("this drive doesn't create short names, so they were not tested")
	}
	for name, path := range spellings {
		if got, err := Resolve(path); err != nil || got != file {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
	for _, bad := range []string{"", ".", "file.txt", `\file.txt`, `C:file.txt`, `\\server\share`, `\\.\C:\x`, file + ":stream", `C:\no such file`} {
		if got, err := Resolve(bad); err == nil {
			t.Errorf("%q should be refused, got %q", bad, got)
		}
	}
}

func shortName(t *testing.T, path string) string {
	t.Helper()
	name, _ := windows.UTF16PtrFromString(path)
	buf := make([]uint16, 512)
	n, err := windows.GetShortPathName(name, &buf[0], uint32(len(buf)))
	if err != nil {
		t.Fatal(err)
	}
	return windows.UTF16ToString(buf[:n])
}

func TestInside(t *testing.T) {
	for _, tc := range []struct {
		folder, path string
		want         bool
	}{
		{`C:\Temp`, `C:\Temp\a`, true},
		{`C:\Temp\`, `c:\TEMP\a\b`, true},
		{`C:\Temp`, `C:\Temp`, false},
		{`C:\Temp`, `C:\Temp2\a`, false},
		{`C:\Temp2`, `C:\Temp\a`, false},
		{`C:\Temp`, `D:\Temp\a`, false},
		{`C:\Temp`, `\\?\C:\Temp\a`, true},
		{``, `C:\Temp`, false},
	} {
		if got := Inside(tc.folder, tc.path); got != tc.want {
			t.Errorf("Inside(%q, %q) = %v", tc.folder, tc.path, got)
		}
	}
}

// Rule 9.
func TestTempFolderMustBeRecognized(t *testing.T) {
	g := NewGuard(pretend())
	for path, ok := range map[string]bool{
		`D:\Users\Me\AppData\Local\Temp`: true, `E:\Temp`: true, `E:\stuff\TMP`: true,
		`D:\`: false, `D:\Users\Me`: false, `D:\Projects\shop`: false, `D:\Temporary`: false,
	} {
		if got := g.CheckTemp(path) == ""; got != ok {
			t.Errorf("%q: accepted is %v, want %v", path, got, ok)
		}
	}
}
