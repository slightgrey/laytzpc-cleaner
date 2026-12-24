package safety

import (
	"os"
	"path/filepath"
	"testing"
)

// Rule 2, on the real locations of the PC that runs the tests. It only asks
// about paths and changes nothing.
func TestThisPCIsProtected(t *testing.T) {
	local, roaming, windir := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"), os.Getenv("SystemRoot")
	home, data := os.Getenv("USERPROFILE"), filepath.Join(local, "LaytzPC Cleaner")
	l, err := ThisPC(data)
	if err != nil {
		t.Fatal(err)
	}
	g := NewGuard(l)
	for _, path := range []string{
		filepath.VolumeName(windir) + `\`, windir, filepath.Join(windir, "System32", "kernel32.dll"), filepath.Join(windir, "Temp"),
		os.Getenv("ProgramFiles") + `\x\y.exe`, os.Getenv("ProgramFiles(x86)") + `\x`, os.Getenv("ProgramData") + `\x`,
		filepath.Dir(home), home, home + `\Desktop`, home + `\Downloads`, home + `\AppData`, local, roaming, local + `\Programs\x\y.exe`,
		data, data + `\settings.json`, roaming + `\Mozilla\Firefox\Profiles\x\places.sqlite`,
		local + `\Google\Chrome\User Data\Default\Login Data`, local + `\BraveSoftware\Brave-Browser\User Data\Default\Cache\x`,
		local + `\Microsoft\Edge\User Data\Default\Cache`, l.AppExecutable,
	} {
		if g.Check(path, true) == "" || g.Check(path, false) == "" {
			t.Errorf("%s should be protected", path)
		}
	}
	for path, byUser := range map[string]bool{
		local + `\Temp\x.tmp`:                                   true,
		home + `\Downloads\big.zip`:                             true,
		local + `\Google\Chrome\User Data\Default\Cache\f_1`:    false,
		local + `\Mozilla\Firefox\Profiles\ab\cache2\entries\x`: false,
		windir + `\Temp\x.tmp`:                                  false,
	} {
		if reason := g.Check(path, true); reason != "" {
			t.Errorf("a rule should be able to clean %s: %s", path, reason)
		}
		if (g.Check(path, false) == "") != byUser {
			t.Errorf("%s: wrong answer for a file chosen by the user", path)
		}
	}
}
