package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const root = "../.."

// Folders that may contain forbidden calls. Tests are always allowed.
var allowed = []string{
	"internal/testutil/", // only tests may import it; see below
	"internal/archtest/", // this check itself
	"internal/safety/",   // the only place that may delete
	"internal/launch/",   // starts the admin helper, a checked installer or a web page
}

func goFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "bin") {
			return filepath.SkipDir
		}
		if strings.HasSuffix(path, ".go") {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 5 {
		t.Fatalf("only found %d Go files; the check is looking in the wrong place", len(files))
	}
	return files
}

func isAllowed(file string) bool {
	if strings.HasSuffix(file, "_test.go") {
		return true
	}
	for _, dir := range allowed {
		if strings.HasPrefix(file, dir) {
			return true
		}
	}
	return false
}

func TestNoDeletionCode(t *testing.T) {
	for _, file := range goFiles(t) {
		if isAllowed(file) {
			continue
		}
		problems, err := FindDeletion(filepath.Join(root, file), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range problems {
			t.Error(p)
		}
	}
}

// The app makes no network requests, except in the update check.
func TestOnlyTheUpdateCheckUsesTheNetwork(t *testing.T) {
	for _, file := range goFiles(t) {
		if strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, "internal/update/") || file == "hooks_uitest.go" {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, file), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			if path, _ := strconv.Unquote(imp.Path.Value); path == "net" || strings.HasPrefix(path, "net/") {
				t.Errorf("%s: imports %s", file, path)
			}
		}
	}
}

func TestEngineDoesNotUseTheUI(t *testing.T) {
	for _, file := range goFiles(t) {
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, file), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		engine := strings.HasPrefix(file, "internal/") && !strings.HasPrefix(file, "internal/app/")
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if engine && (strings.HasPrefix(path, "github.com/wailsapp/") || path == "laytzpc-cleaner/internal/app") {
				t.Errorf("%s: the engine must not import %s", file, path)
			}
			if path == "laytzpc-cleaner/internal/testutil" && !strings.HasSuffix(file, "_test.go") {
				t.Errorf("%s: only tests may import testutil", file)
			}
		}
	}
}

func TestTheCheckFindsDeletionCode(t *testing.T) {
	for name, src := range map[string]string{
		"plain":        `import "os"; func f() { os.Remove("x") }`,
		"renamed":      `import safe "os"; func f() { safe.RemoveAll("x") }`,
		"as a value":   `import "os"; var f = os.Remove`,
		"dot import":   `import . "os"; func f() { Remove("x") }`,
		"root method":  `import "os"; func f(r *os.Root) { r.RemoveAll("x") }`,
		"windows":      `import "golang.org/x/sys/windows"; func f() { windows.DeleteFile(nil) }`,
		"by handle":    `import "golang.org/x/sys/windows"; var f = windows.SetFileInformationByHandle`,
		"loaded":       `var name = "SHFileOperationW"`,
		"recycle bin":  `var name = "{3ad05575-8857-4850-9277-11b85bdb8e09}"`,
		"run commands": `import "os/exec"; func f() { exec.Command("cmd", "/c", "del", "x").Run() }`,
	} {
		t.Run(name, func(t *testing.T) {
			problems, err := FindDeletion("x.go", "package x; "+src)
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) == 0 {
				t.Error("the check missed this")
			}
		})
	}
	problems, err := FindDeletion("x.go", `package x; import "os"; func f() { os.ReadFile("x") }`)
	if err != nil || len(problems) != 0 {
		t.Errorf("harmless code was reported: %v %v", problems, err)
	}
}
