package main

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"

	"laytzpc-cleaner/internal/appinfo"
)

// notices collects the licenses of everything that is part of the app. It fails
// if one is missing, so that nothing is left out by mistake.
func notices(app, out string) error {
	info, err := buildinfo.ReadFile(app)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s includes the software below. Thank you to everyone who made it.\r\n", appinfo.Name)
	add := func(name string, folders ...string) error {
		text, err := license(folders...)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		fmt.Fprintf(&b, "\r\n%s\r\n%s\r\n\r\n%s\r\n", strings.Repeat("=", 78), name, text)
		return nil
	}
	err = add("Go "+strings.TrimPrefix(info.GoVersion, "go"), runtime.GOROOT(), filepath.Dir(build.Default.GOROOT))
	cache := os.Getenv("GOMODCACHE")
	if cache == "" {
		cache = filepath.Join(filepath.SplitList(build.Default.GOPATH)[0], "pkg", "mod")
	}
	wails := ""
	for _, m := range info.Deps {
		folder := filepath.Join(cache, filepath.FromSlash(escape(m.Path))+"@"+m.Version)
		err = errors.Join(err, add(m.Path+" "+m.Version, folder))
		if m.Path == "github.com/wailsapp/wails/v3" { // it has code with other licenses inside
			wails = folder
			for _, part := range []string{"webview2/webviewloader", "go-common-file-dialog"} {
				err = errors.Join(err, add(part+", part of Wails", filepath.Join(folder, "internal", filepath.FromSlash(part))))
			}
		}
	}

	data, readErr := os.ReadFile("frontend/package-lock.json")
	if readErr != nil {
		return readErr
	}
	var lock struct {
		Packages map[string]struct {
			Version string
			Dev     bool
		}
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return err
	}
	var used []string
	for folder, p := range lock.Packages {
		// Some of Tailwind's own styles end up in the app.
		if folder != "" && (!p.Dev || folder == "node_modules/tailwindcss") {
			used = append(used, folder)
		}
	}
	sort.Strings(used)
	for _, folder := range used {
		name := folder[strings.LastIndex(folder, "node_modules/")+len("node_modules/"):]
		folders := []string{filepath.FromSlash(path.Join("frontend", folder))}
		if name == "@wailsio/runtime" { // part of Wails, but its package leaves the license out
			folders = append(folders, wails)
		}
		err = errors.Join(err, add(name+" "+lock.Packages[folder].Version, folders...))
	}
	if err != nil {
		return err
	}
	return os.WriteFile(out, b.Bytes(), 0o644)
}

func license(folders ...string) (string, error) {
	for _, folder := range folders {
		files, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		for _, f := range files {
			if name := strings.ToUpper(f.Name()); !f.IsDir() && (strings.HasPrefix(name, "LICENSE") || strings.HasPrefix(name, "LICENCE") || strings.HasPrefix(name, "COPYING")) {
				data, err := os.ReadFile(filepath.Join(folder, f.Name()))
				if err != nil {
					return "", err
				}
				text := strings.ReplaceAll(string(data), "\r\n", "\n")
				return strings.ReplaceAll(strings.TrimSpace(text), "\n", "\r\n"), nil
			}
		}
	}
	return "", errors.New("no license file found")
}

// escape writes a module path the way Go's cache does: "A" becomes "!a".
func escape(module string) string {
	var b strings.Builder
	for _, r := range module {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
