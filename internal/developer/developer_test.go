package developer

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/logger"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/testutil"
)

const cl = testutil.Cluster

func TestFind(t *testing.T) {
	root := testutil.Dir(t)
	work := testutil.Folder(t, root, "work")
	pkg := func(size int, parts ...string) string {
		dir := testutil.Folder(t, append([]string{work}, parts...)...)
		testutil.File(t, 1, dir, "package.json")
		testutil.File(t, size, dir, "node_modules", "a", "index.js")
		return dir
	}
	shop := pkg(5*cl, "shop")
	testutil.File(t, 1, shop, "package-lock.json")
	testutil.File(t, 1, shop, "node_modules", "b", "package.json")
	testutil.File(t, 1, shop, "node_modules", "b", "node_modules", "c", "x.js")
	mono := pkg(9*cl, "mono")
	testutil.File(t, 1, mono, "pnpm-lock.yaml")
	testutil.Folder(t, mono, "node_modules", ".pnpm")
	web := pkg(2*cl, "mono", "packages", "web")
	loose := pkg(3*cl, "loose")
	for _, name := range []string{"package.json"} {
		testutil.Age(t, filepath.Join(loose, name), 24*400, 24*400)
	}
	// None of these may be offered.
	pkg(cl, ".vscode", "extensions", "x")
	pkg(cl, ".cursor-server", "x")
	testutil.File(t, 1, work, "bare", "node_modules", "a.js")
	app := pkg(cl, "Editor")
	testutil.File(t, 1, app, "resources", "app", "package.json")
	testutil.File(t, MinBackup, app, "app.zip")
	excluded := pkg(cl, "excluded")

	// Laragon: only node_modules and backups inside www.
	laragon := testutil.Folder(t, work, "laragon")
	testutil.File(t, 1, laragon, "laragon.exe")
	site := pkg(4*cl, "laragon", "www", "site")
	testutil.File(t, 1, site, "index.php")
	pkg(cl, "laragon", "etc", "apps", "tool")
	testutil.File(t, 1, laragon, "data", "mysql-8", "ibdata1")
	testutil.File(t, MinBackup, laragon, "data", "mysql-8", "old.sql")
	testutil.File(t, 1, site, "db", "ibdata1")
	testutil.File(t, MinBackup, site, "db", "copy.sql")
	dump := testutil.File(t, MinBackup+cl, site, "Dump.SQL")

	backup := testutil.File(t, MinBackup+2*cl, work, "site.wpress")
	testutil.File(t, MinBackup-cl, work, "small.zip")
	testutil.File(t, MinBackup, work, "movie.mp4")
	testutil.File(t, MinBackup, shop, "node_modules", "a", "data.gz")
	readOnly := testutil.File(t, MinBackup, work, "keep.bak")
	testutil.AddAttributes(t, readOnly, windows.FILE_ATTRIBUTE_READONLY)
	defer testutil.ClearReadOnly(t, readOnly)

	g := safety.NewGuard(safety.Locations{})
	f := &Finder{Guard: g, Deleter: &safety.Deleter{Guard: g, Excludes: safety.NewExcludes([]string{excluded})}}
	r, err := f.Find(context.Background(), []string{shop, work, work})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range r.Projects {
		got = append(got, fmt.Sprintf("%s %d %v %v", p.Path, p.SizeOnDisk/cl, p.NoLockfile, p.SharedStore))
	}
	want := []string{fmt.Sprintf("%s %d false false", shop, 5+MinBackup/cl), mono + " 9 false true", site + " 4 true false", loose + " 3 true false", web + " 2 false false"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if r.Projects[3].LastActivity >= r.Projects[0].LastActivity || r.Projects[3].Files != 1 {
		t.Errorf("wrong details: %+v", r.Projects[3])
	}
	if len(r.Backups) != 2 || r.Backups[0].Path != backup || r.Backups[1].Path != dump {
		t.Errorf("got backups %+v", r.Backups)
	}
	if r, err := f.Find(context.Background(), []string{filepath.Join(work, ".vscode"), filepath.Join(work, "gone")}); err != nil || len(r.Projects) != 0 || r.Unread != 2 {
		t.Errorf("got %+v, %v", r, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.Find(ctx, []string{work}); err == nil {
		t.Error("a cancelled search has no results")
	}
}

// tools are pretend ones. This test program plays docker.exe; see TestMain.
func tools(t *testing.T, scripts map[string]string) (safety.Tools, *safety.Deleter, string) {
	t.Helper()
	home := testutil.Dir(t)
	bin := testutil.Folder(t, home, "bin")
	for name, script := range scripts {
		if name == "docker.exe" {
			copyFile(t, os.Args[0], filepath.Join(bin, name))
			t.Setenv("PRETEND_DOCKER", script)
			continue
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte("@echo off\r\n"+script+"\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return safety.Tools{Folder: home}, &safety.Deleter{Guard: safety.NewGuard(safety.Locations{})}, home
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

type record struct{ lines []logger.Entry }

func (r *record) Write(e logger.Entry) error { r.lines = append(r.lines, e); return nil }
func (r *record) Close(bool) error           { return nil }

func cache(id safety.CommandID) Cache {
	return Caches[slices.IndexFunc(Caches, func(c Cache) bool { return c.ID == id })]
}

func TestNPM(t *testing.T) {
	tl, d, home := tools(t, map[string]string{"npm.cmd": `if "%1"=="config" (echo %FAKE_CACHE%) else (del /q "%FAKE_CACHE%\_cacache\*")`})
	folder := filepath.Join(home, "npm-cache")
	t.Setenv("FAKE_CACHE", folder)
	testutil.File(t, 3*cl, folder, "_cacache", "x")
	testutil.File(t, cl, folder, "_logs", "y")
	c, ctx := cache(safety.CleanNPM), context.Background()
	s := c.Look(ctx, tl, d)
	if s.Problem != "" || s.Size != 3*cl || s.Command != "npm cache clean --force" || s.Program != filepath.Join(home, "bin", "npm.cmd") {
		t.Fatalf("got %+v", s)
	}
	log := &record{}
	if freed, problem := c.Clean(ctx, tl, d, log); freed != 3*cl || problem != "" {
		t.Fatalf("got %d, %q", freed, problem)
	}
	if len(log.lines) != 2 || log.lines[0].Result != logger.Running || log.lines[1].Result != logger.Ran || log.lines[1].Size != 3*cl {
		t.Errorf("got %+v", log.lines)
	}
}

func TestComposerWithAnOddCacheFolder(t *testing.T) {
	tl, d, home := tools(t, map[string]string{"composer.bat": `if "%1"=="clear-cache" (echo ran>"%FAKE_HOME%\ran.txt")` + "\r\n" +
		`if "%3"=="cache-dir" echo %FAKE_HOME%/Composer` + "\r\nif \"%3\"==\"cache-files-dir\" echo %FAKE_FILES%\r\n" +
		`if "%3"=="cache-repo-dir" echo %FAKE_HOME%/Composer/repo` + "\r\nif \"%3\"==\"cache-vcs-dir\" echo %FAKE_HOME%/Composer/vcs"})
	t.Setenv("FAKE_HOME", home)
	t.Setenv("FAKE_FILES", filepath.Join(home, "Composer", "files"))
	testutil.File(t, 2*cl, home, "Composer", "files", "x.zip")
	photos := testutil.File(t, cl, home, "Photos", "a.jpg")
	c, ctx := cache(safety.CleanComposer), context.Background()
	if s := c.Look(ctx, tl, d); s.Problem != "" || s.Size != 2*cl {
		t.Fatalf("got %+v", s)
	}
	// Composer would empty this folder without a question.
	t.Setenv("FAKE_FILES", filepath.Dir(photos))
	log := &record{}
	if _, problem := c.Clean(ctx, tl, d, log); !strings.Contains(problem, "unusual cache folder") {
		t.Fatalf("got %q", problem)
	}
	if testutil.Exists(filepath.Join(home, "ran.txt")) || log.lines[0].Result != logger.Skipped {
		t.Error("the command must not run")
	}
}

func TestDocker(t *testing.T) {
	ctx := context.Background()
	builder, images := cache(safety.CleanDockerBuilder), cache(safety.CleanDockerImages)
	for name, want := range map[string]string{"off": "isn't running", "remote": "another computer", "odd": "couldn't be read", "": "Not installed"} {
		scripts := map[string]string{"docker.exe": name}
		if name == "" {
			scripts = nil
		}
		tl, d, _ := tools(t, scripts)
		log := &record{}
		if s := builder.Look(ctx, tl, d); !strings.Contains(s.Problem, want) {
			t.Errorf("%s: got %q", name, s.Problem)
		}
		if _, problem := images.Clean(ctx, tl, d, log); !strings.Contains(problem, want) || log.lines[0].Result != logger.Skipped {
			t.Errorf("%s: got %q, %+v", name, problem, log.lines)
		}
	}
	tl, d, _ := tools(t, map[string]string{"docker.exe": "on"})
	if s := builder.Look(ctx, tl, d); s.Size != 1_500_000_000 || s.Problem != "" {
		t.Errorf("got %+v", s)
	}
	if s := images.Look(ctx, tl, d); s.Size != 300_000_000 || s.Problem != "" {
		t.Errorf("got %+v", s)
	}
	if u := DockerUsage(ctx, tl); len(u) != 3 || u[1] != (Usage{"Local Volumes", 256_500_000}) {
		t.Errorf("got %+v", u)
	}
	if freed, problem := builder.Clean(ctx, tl, d, &record{}); freed != 1_200_000_000 || problem != "" {
		t.Errorf("got %d, %q", freed, problem)
	}
	if freed, problem := images.Clean(ctx, tl, d, &record{}); freed != 0 || problem != "" {
		t.Errorf("got %d, %q", freed, problem)
	}
}

func TestDockerSizes(t *testing.T) {
	for text, want := range map[string]int64{"0B": 0, "158B": 158, "1.114kB (49%)": 1114, "2.5GB": 2_500_000_000, "1 TB": 1_000_000_000_000} {
		if got, err := dockerBytes(text); err != nil || got != want {
			t.Errorf("%s: got %d, %v", text, got, err)
		}
	}
	if _, err := dockerBytes("N/A"); err == nil {
		t.Error("N/A is not a size")
	}
}

// pretendDocker answers like Docker 29, in one of a few moods.
func pretendDocker(mood string, args []string) int {
	line := strings.Join(args, " ")
	switch {
	case strings.HasPrefix(line, "context inspect"):
		if mood == "remote" {
			fmt.Println("ssh://server")
		} else {
			fmt.Println("npipe:////./pipe/dockerDesktopLinuxEngine")
		}
		return 0
	case mood == "off":
		fmt.Fprintln(os.Stderr, "failed to connect to the docker API")
		return 1
	case mood == "odd":
		fmt.Println("something else")
	case line == "system df --format json":
		fmt.Println(`{"Active":"2","Reclaimable":"2.498GB (94%)","Size":"2.631GB","TotalCount":"6","Type":"Images"}`)
		fmt.Println(`{"Active":"0","Reclaimable":"256.5MB (100%)","Size":"256.5MB","TotalCount":"1","Type":"Local Volumes"}`)
		fmt.Println(`{"Active":"0","Reclaimable":"1.5GB","Size":"1.5GB","TotalCount":"17","Type":"Build Cache"}`)
	case line == "image ls --filter dangling=true --format json":
		fmt.Println(`{"ID":"a","Repository":"<none>","Size":"100MB"}` + "\n" + `{"ID":"b","Repository":"<none>","Size":"200MB"}`)
	case line == "builder prune --force":
		fmt.Println("ID  RECLAIMABLE  SIZE\nabc  true  1.2GB\nTotal:\t1.2GB")
	case line == "image prune --force":
		fmt.Println("Total reclaimed space: 0B")
	default:
		fmt.Fprintln(os.Stderr, "unexpected: "+line)
		return 1
	}
	return 0
}

func TestMain(m *testing.M) {
	if strings.EqualFold(filepath.Base(os.Args[0]), "docker.exe") {
		os.Exit(pretendDocker(os.Getenv("PRETEND_DOCKER"), os.Args[1:]))
	}
	os.Exit(m.Run())
}
