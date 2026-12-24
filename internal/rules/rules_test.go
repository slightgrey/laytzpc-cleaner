package rules

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	builtin "laytzpc-cleaner/rules"

	"laytzpc-cleaner/internal/winapi"
)

func TestBuiltInRulesAreValid(t *testing.T) {
	rules, problems := Load(builtin.Files)
	for _, p := range problems {
		t.Error(p)
	}
	defaults := map[string]bool{"user-temp": true, "display-caches": true, "crash-reports": true, "browser-caches": false}
	seen := map[string]bool{}
	for _, r := range rules {
		seen[r.Category] = true
		if want, ok := defaults[r.Category]; ok && (r.DefaultEnabled != want || r.Risk != Safe || r.RequiresAdmin) {
			t.Errorf("%s has the wrong default, label or admin setting", r.ID)
		}
	}
	for category := range defaults {
		if !seen[category] {
			t.Errorf("no rule for %s", category)
		}
	}
}

const good = `{"schemaVersion":1,"id":"a","category":"a","name":"A","description":"A.",
"locations":[{"basePath":"%TEMP%","include":["**/*"],"exclude":[]}],
"minAgeHours":24,"risk":"safe","requiresAdmin":false,"defaultEnabled":true,"skipIfRunning":[]}`

// Rule 9.
func TestInvalidRulesAreDisabled(t *testing.T) {
	files := fstest.MapFS{"good.json": {Data: []byte(good)}}
	for name, change := range map[string][2]string{
		"version":          {`"schemaVersion":1`, `"schemaVersion":2`},
		"no version":       {`"schemaVersion":1,`, ``},
		"no name":          {`"name":"A",`, ``},
		"no risk":          {`"risk":"safe",`, ``},
		"unknown risk":     {`"safe"`, `"dangerous"`},
		"no admin":         {`"requiresAdmin":false,`, ``},
		"no default":       {`"defaultEnabled":true,`, ``},
		"no age":           {`"minAgeHours":24,`, ``},
		"negative age":     {`24`, `-1`},
		"no locations":     {`[{"basePath":"%TEMP%","include":["**/*"],"exclude":[]}]`, `[]`},
		"no exclude":       {`,"exclude":[]`, ``},
		"empty include":    {`["**/*"]`, `[]`},
		"parent folder":    {`**/*`, `../*`},
		"hidden parent":    {`**/*`, `a/../../b`},
		"absolute pattern": {`**/*`, `C:/Windows/*`},
		"rooted pattern":   {`**/*`, `/Windows/*`},
		"backslashes":      {`**/*`, `a\\b`},
		"fixed drive":      {`%TEMP%`, `C:\\Temp`},
		"unknown variable": {`%TEMP%`, `%USERPROFILE%\\x`},
		"whole app data":   {`%TEMP%`, `%LOCALAPPDATA%`},
		"base goes up":     {`%TEMP%`, `%TEMP%\\..\\x`},
		"network":          {`%TEMP%`, `\\\\server\\share`},
		"windows as user":  {`%TEMP%`, `{Windows}\\Temp`},
		"admin variable":   {`"requiresAdmin":false`, `"requiresAdmin":true`},
		"program path":     {`"skipIfRunning":[]`, `"skipIfRunning":["C:\\x.exe"]`},
		"unknown field":    {`"id"`, `"command":"del","id"`},
		"not JSON":         {`{"schemaVersion"`, `schemaVersion`},
		"same ID":          {`"name":"A"`, `"name":"B"`},
	} {
		text := strings.Replace(good, change[0], change[1], 1)
		if text == good {
			t.Fatalf("%s: nothing was changed", name)
		}
		files["z "+name+".json"] = &fstest.MapFile{Data: []byte(text)}
	}
	rules, problems := Load(files)
	if len(rules) != 1 || rules[0].Name != "A" {
		t.Errorf("only the good rule should be left, got %+v", rules)
	}
	if want := len(files) - 1; len(problems) != want {
		t.Errorf("got %d problems, want %d:\n%v", len(problems), want, problems)
	}
}

// Rule 9.
func TestMissingVariables(t *testing.T) {
	l := Location{BasePath: `%LOCALAPPDATA%\D3DSCache`}
	for _, value := range []string{"", "  ", "relative", `\\server\share`, "%OTHER%"} {
		if got, err := l.Expand(func(string) string { return value }, nil); err == nil {
			t.Errorf("%q should be refused, got %q", value, got)
		}
	}
	if got, err := l.Expand(func(string) string { return `D:\Local` }, nil); err != nil || got != `D:\Local\D3DSCache` {
		t.Errorf("got %q, %v", got, err)
	}
}

func location(t *testing.T, include, exclude string) Location {
	t.Helper()
	var l Location
	for _, p := range strings.Fields(include) {
		parsed, err := parsePattern(strings.ReplaceAll(p, "_", " "))
		if err != nil {
			t.Fatal(err)
		}
		l.include = append(l.include, parsed)
	}
	for _, p := range strings.Fields(exclude) {
		parsed, err := parsePattern(p)
		if err != nil {
			t.Fatal(err)
		}
		l.exclude = append(l.exclude, parsed)
	}
	return l
}

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		include, exclude, path string
		want                   bool
	}{
		{"**/*", "", `a.tmp`, true},
		{"**/*", "", `x\y\a.tmp`, true},
		{"**/*", "", ``, false},
		{"*", "", `a.tmp`, true},
		{"*", "", `x\a.tmp`, false},
		{"thumbcache_*.db", "", `THUMBCACHE 256.DB`, true}, // _ is a space in this test
		{"thumbcache_*.db", "", `iconcache 256.db`, false},
		{"thumbcache_*.db", "", `sub\thumbcache 256.db`, false},
		{"*/Code_Cache/**/*", "", `Default\Code Cache\js\x`, true},
		{"*/Code_Cache/**/*", "", `Default\Code Cache`, false},
		{"*/Code_Cache/**/*", "", `Default\Cookies`, false},
		{"*/Cache/**/*", "", `Default\Service Worker\Cache\x`, false},
		{"**/*", "keep/**", `keep\x`, false},
		{"**/*", "keep", `keep\deep\x`, false},
		{"**/*", "*.log", `a.LOG`, false},
		{"a/**/z", "", `a\z`, true},
		{"a/**/z", "", `a\b\c\z`, true},
		{"a*b*c", "", `aXbXbXc`, true},
		{"a*b*c", "", `aXc`, false},
	} {
		if got := location(t, tc.include, tc.exclude).Match(tc.path, false); got != tc.want {
			t.Errorf("include %s, exclude %s, %q: got %v", tc.include, tc.exclude, tc.path, got)
		}
	}
	l := location(t, "*/Cache/**/*", "")
	for path, want := range map[string]bool{``: true, `Default`: true, `Default\Cache`: true, `Default\Cache\x`: true, `Default\Network`: false} {
		if got := l.MayContain(path); got != want {
			t.Errorf("MayContain(%q) = %v", path, got)
		}
	}
}

func TestAgeUsesTheLaterDate(t *testing.T) {
	now := time.Now()
	ft := func(age time.Duration) int64 { return now.Add(-age).UnixMicro()*10 + 116444736000000000 }
	r := Rule{MinAge: 24 * time.Hour}
	const old, recent = 1000 * time.Hour, time.Hour
	for _, tc := range []struct {
		created, modified time.Duration
		want              bool
	}{{old, old, true}, {recent, old, false}, {old, recent, false}, {recent, recent, false}} {
		if got := r.OldEnough(&winapi.DirEntry{Created: ft(tc.created), Modified: ft(tc.modified)}, now); got != tc.want {
			t.Errorf("created %v ago, modified %v ago: got %v", tc.created, tc.modified, got)
		}
	}
	if r.OldEnough(&winapi.DirEntry{}, now) {
		t.Error("an unknown date is never old enough")
	}
	if !(&Rule{}).OldEnough(&winapi.DirEntry{Created: ft(0), Modified: ft(0)}, now) {
		t.Error("without a minimum age, everything is old enough")
	}
}
