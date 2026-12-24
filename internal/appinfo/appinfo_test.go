package appinfo

import (
	"os"
	"regexp"
	"testing"
)

func TestEveryFileHasTheSameVersion(t *testing.T) {
	version := regexp.MustCompile(`(?i)(?:(?:file|product)_?version"\s*:|name="laytzpc-cleaner[a-z-]*" version=)\s*"([^"]+)"`)
	for name, count := range map[string]int{"info.json": 4, "helper.json": 4, "wails.exe.manifest": 1, "helper.exe.manifest": 1} {
		data, err := os.ReadFile("../../build/windows/" + name)
		if err != nil {
			t.Fatal(err)
		}
		found := version.FindAllStringSubmatch(string(data), -1)
		if len(found) != count {
			t.Errorf("%s: found %d versions, want %d", name, len(found), count)
		}
		for _, v := range found {
			if v[1] != Version {
				t.Errorf("%s says version %s, but the app is %s", name, v[1], Version)
			}
		}
	}
}
