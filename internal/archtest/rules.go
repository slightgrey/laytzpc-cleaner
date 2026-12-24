// Package archtest checks the source code for things that aren't allowed: deletion
// code in the wrong place, and engine code that depends on the UI. It catches
// known ways to delete, replace or run things. It is a safety net, not proof.
package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// Functions that delete, replace or run something, by import path.
var forbiddenCalls = map[string][]string{
	"os": {"Remove", "RemoveAll", "Rename", "Truncate", "StartProcess", "OpenRoot", "OpenInRoot", "Chmod"},
	"syscall": {"DeleteFile", "RemoveDirectory", "MoveFile", "Unlink", "Rmdir", "Rename", "SetFileAttributes",
		"StartProcess", "CreateProcess", "CreateProcessAsUser"},
	"golang.org/x/sys/windows": {"DeleteFile", "RemoveDirectory", "MoveFile", "MoveFileEx", "Unlink", "Rmdir", "Rename",
		"SetFileInformationByHandle", "NtSetInformationFile", "SetFileAttributes", "ShellExecute",
		"CreateProcess", "CreateProcessAsUser", "FILE_FLAG_DELETE_ON_CLOSE", "DELETE", "DeviceIoControl"},
}

// Imports that exist to run programs.
var forbiddenImports = []string{"os/exec"}

// Windows functions and objects loaded by name.
var forbiddenNames = []string{
	"DeleteFile", "RemoveDirectory", "MoveFile", "ReplaceFile", "SetFileInformationByHandle", "NtSetInformationFile",
	"NtDeleteFile", "ZwDeleteFile", "SHFileOperation", "SHEmptyRecycleBin", "ShellExecute", "CreateProcess", "WinExec",
	"3AD05575-8857-4850-9277-11B85BDB8E09", // the FileOperation object behind Recycle Bin moves
}

// Problem is one forbidden thing found in the source.
type Problem struct {
	Pos  token.Position
	What string
}

func (p Problem) String() string { return fmt.Sprintf("%s: %s", p.Pos, p.What) }

// FindDeletion lists the forbidden calls in one Go source file.
func FindDeletion(filename string, src any) ([]Problem, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var problems []Problem
	add := func(n ast.Node, format string, args ...any) {
		problems = append(problems, Problem{fset.Position(n.Pos()), fmt.Sprintf(format, args...)})
	}

	names := map[string]string{} // local package name to import path
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		for _, bad := range forbiddenImports {
			if path == bad {
				add(imp, "imports %s", path)
			}
		}
		if _, watched := forbiddenCalls[path]; !watched {
			continue
		}
		name := path[strings.LastIndexByte(path, '/')+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			add(imp, "dot import of %s hides what is called", path)
		}
		names[name] = path
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if pkg, ok := n.X.(*ast.Ident); ok {
				for _, bad := range forbiddenCalls[names[pkg.Name]] {
					if n.Sel.Name == bad {
						add(n, "uses %s.%s", pkg.Name, bad)
						return false
					}
				}
			}
			if n.Sel.Name == "RemoveAll" || n.Sel.Name == "Truncate" {
				add(n, "calls a %s method", n.Sel.Name)
			}
		case *ast.BasicLit:
			if n.Kind == token.STRING {
				for _, bad := range forbiddenNames {
					if strings.Contains(strings.ToLower(n.Value), strings.ToLower(bad)) {
						add(n, "names the Windows function %s", bad)
					}
				}
			}
		}
		return true
	})
	return problems, nil
}
