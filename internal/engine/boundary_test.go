package engine_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/jinhuang712/pmo/"

// sourceFile is one Go file that is not a test, parsed.
type sourceFile struct {
	path string
	file *ast.File
}

// packageFiles parses the Go files of a folder that are not tests.
func packageFiles(t *testing.T, dir string) []sourceFile {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var out []sourceFile
	fset := token.NewFileSet()
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, sourceFile{p, f})
	}
	return out
}

func importsOf(sf sourceFile) []string {
	var out []string
	for _, imp := range sf.file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err == nil {
			out = append(out, path)
		}
	}
	return out
}

// root is the folder of the module, two above this one.
func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Fatalf("no go.mod in %s", dir)
	}
	return dir
}

// The command imports no package of pmo but the engine: every rule is reached through it.
func TestCommandImportsOnlyTheEngine(t *testing.T) {
	for _, sf := range packageFiles(t, filepath.Join(root(t), "internal", "cli")) {
		for _, imp := range importsOf(sf) {
			if strings.HasPrefix(imp, module) && imp != module+"internal/engine" {
				t.Errorf("%s imports %s; the command may import no package of pmo but internal/engine", sf.path, imp)
			}
		}
	}
}

// printers are the names by which a package writes to the terminal.
var printers = map[string][]string{
	"os":  {"Stdout", "Stderr", "Stdin"},
	"fmt": {"Print", "Printf", "Println"},
}

// The engine reads no flags, knows nothing of the command and prints nothing: a caller says what it returns.
func TestEngineNeitherParsesNorPrints(t *testing.T) {
	for _, sf := range packageFiles(t, ".") {
		for _, imp := range importsOf(sf) {
			if imp == "flag" || imp == "log" || imp == module+"internal/cli" {
				t.Errorf("%s imports %s", sf.path, imp)
			}
		}
		ast.Inspect(sf.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && slices.Contains(printers[pkg.Name], sel.Sel.Name) {
				t.Errorf("%s uses %s.%s; the engine gives back what is to be said, and prints nothing", sf.path, pkg.Name, sel.Sel.Name)
			}
			return true
		})
	}
}

// The packages below the engine know neither the engine nor the command, so that the engine is the one way through.
func TestLowerPackagesDoNotReachUp(t *testing.T) {
	r := root(t)
	dirs, err := filepath.Glob(filepath.Join(r, "internal", "*"))
	if err != nil {
		t.Fatal(err)
	}
	dirs = append(dirs, filepath.Join(r, "cmd", "pmo-synth"))
	for _, dir := range dirs {
		switch filepath.Base(dir) {
		case "cli", "engine":
			continue
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		for _, sf := range packageFiles(t, dir) {
			for _, imp := range importsOf(sf) {
				if imp == module+"internal/engine" || imp == module+"internal/cli" {
					t.Errorf("%s imports %s; a package below the engine may not", sf.path, imp)
				}
			}
		}
	}
}
