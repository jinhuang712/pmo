package views

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/jinhuang712/pmo/internal/store"
)

var (
	pascalTestSymRe = regexp.MustCompile(`\bTest[A-Z][A-Za-z0-9_]*\b`)
	snakeTestSymRe  = regexp.MustCompile(`\btest_[a-z][a-z0-9_]*\b`)
	camelTestSymRe  = regexp.MustCompile(`\btest[A-Z][A-Za-z0-9_]*\b`)
	cargoTestCmdRe  = regexp.MustCompile(`\bcargo\s+test\b([^,;&|]*)`)
	codeFileRefRe   = regexp.MustCompile(`(?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+\.(?:go|py|rs|js|ts|jsx|tsx|mjs|cjs)\b`)

	goTestDeclRe   = regexp.MustCompile(`^\s*func\s+(Test[A-Z][A-Za-z0-9_]*)\s*\(`)
	pyTestFuncRe   = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(test_[A-Za-z0-9_]+)\s*\(`)
	pyTestClassRe  = regexp.MustCompile(`^\s*class\s+(Test[A-Z][A-Za-z0-9_]*)\b`)
	rustAttrRe     = regexp.MustCompile(`#\[(?:[a-zA-Z0-9_]+::)*test\b`)
	rustFnDeclRe   = regexp.MustCompile(`^\s*(?:pub\s+)?(?:async\s+)?fn\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	jsTestFuncRe   = regexp.MustCompile(`(?:^|\s)(?:export\s+)?(?:async\s+)?function\s+(test[A-Z][A-Za-z0-9_]*)\s*\(`)
	rustFilterFlag = map[string]bool{"-p": true, "--package": true, "--bin": true, "--test": true, "--example": true, "--features": true, "--manifest-path": true, "--target": true}
)

type langTests struct {
	has  bool
	syms map[string]bool
}

func (l *langTests) add(sym string) {
	if l.syms == nil {
		l.syms = map[string]bool{}
	}
	l.syms[sym] = true
}

func (l *langTests) join(o langTests) {
	l.has = l.has || o.has
	for sym := range o.syms {
		l.add(sym)
	}
}

type proofCatalog struct {
	goT   langTests
	pyT   langTests
	rustT langTests
	jsT   langTests
}

// scanners is how many files are read at once for the tests they declare. Reading them waits for the disk, and a
// project can have a thousand of them behind the first line of a summary.
const scanners = 8

// collectProofCatalog finds the tests that the files under dir declare.
func collectProofCatalog(dir string) proofCatalog {
	files := make(chan string, scanners)
	found := make([]proofCatalog, scanners)
	var wg sync.WaitGroup
	for i := range found {
		wg.Go(func() {
			for path := range files {
				found[i].scanFile(path, filepath.Base(path))
			}
		})
	}
	walkFiles(dir, func(path string) { files <- path })
	close(files)
	wg.Wait()
	var cat proofCatalog
	for _, c := range found {
		cat.goT.join(c.goT)
		cat.pyT.join(c.pyT)
		cat.rustT.join(c.rustT)
		cat.jsT.join(c.jsT)
	}
	return cat
}

// walkFiles gives every file under dir that can hold a test, outside the folders of tools and dependencies.
func walkFiles(dir string, file func(path string)) {
	_ = filepath.WalkDir(filepath.Clean(dir), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipAuditDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeNamedPipe == 0 {
			file(path)
		}
		return nil
	})
}

func (c *proofCatalog) scanFile(path, name string) {
	switch {
	case strings.HasSuffix(name, "_test.go"):
		if scanFileLines(path, &c.goT, goTestDeclRe) {
			c.goT.has = true
		}
	case isPythonTestFile(name):
		if scanFileLines(path, &c.pyT, pyTestFuncRe, pyTestClassRe) {
			c.pyT.has = true
		}
	case strings.HasSuffix(name, ".rs"):
		scanRustTestFile(path, name, &c.rustT)
	case isJSTestFile(name):
		scanFileLines(path, &c.jsT, jsTestFuncRe)
		c.jsT.has = len(c.jsT.syms) > 0
	}
}

func skipAuditDir(name string) bool {
	switch name {
	case ".git", "vendor", "node_modules", "dist", "target", "__pycache__", ".venv", "build":
		return true
	}
	return false
}

func isPythonTestFile(name string) bool {
	return strings.HasSuffix(name, ".py") && (strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test.py"))
}

func isJSTestFile(name string) bool {
	if !strings.Contains(name, ".test.") && !strings.Contains(name, ".spec.") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".js", ".ts", ".jsx", ".tsx", ".mjs", ".cjs":
		return true
	}
	return false
}

// newLines reads a file line by line, most files in one read. A line that is longer than the buffer ends the file.
func newLines(f *os.File) *bufio.Scanner {
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), bufio.MaxScanTokenSize)
	return sc
}

func scanFileLines(path string, dst *langTests, res ...*regexp.Regexp) bool {
	f, err := store.OpenRegular(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	sc := newLines(f)
	for sc.Scan() {
		line := sc.Text()
		for _, re := range res {
			if m := re.FindStringSubmatch(line); m != nil {
				dst.add(m[1])
			}
		}
	}
	return true
}

func scanRustTestFile(path, name string, dst *langTests) {
	f, err := store.OpenRegular(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	if strings.HasSuffix(name, "_test.rs") || strings.Contains(filepath.ToSlash(path), "/tests/") {
		dst.has = true
	}
	pendingTest := false
	sc := newLines(f)
	for sc.Scan() {
		line := sc.Text()
		trim := strings.TrimSpace(line)
		if rustAttrRe.MatchString(trim) {
			pendingTest = true
			dst.has = true
			continue
		}
		if !pendingTest || trim == "" || strings.HasPrefix(trim, "#[") {
			continue
		}
		if m := rustFnDeclRe.FindStringSubmatch(line); m != nil {
			dst.add(m[1])
		}
		pendingTest = false
	}
}

type missingRefCollector struct {
	refs []string
	seen map[string]bool
}

func (c *missingRefCollector) add(ref string) {
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	if !c.seen[ref] {
		c.seen[ref] = true
		c.refs = append(c.refs, ref)
	}
}

func (c *missingRefCollector) addMatches(s string, re *regexp.Regexp, has func(string) bool) {
	for _, sym := range re.FindAllString(s, -1) {
		if !has(sym) {
			c.add(sym)
		}
	}
}

func (c *missingRefCollector) addMissingCargo(s string, syms map[string]bool) {
	for _, m := range cargoTestCmdRe.FindAllStringSubmatch(s, -1) {
		if tok := cargoMissingSym(m[1], syms); tok != "" {
			c.add(tok)
		}
	}
}

func missingTestSymbols(proof string, ps *proofScanner) []string {
	cleaned := codeFileRefRe.ReplaceAllString(proof, " ")
	if !hasAnyTestCandidate(cleaned) {
		return nil
	}
	cat := ps.tests()
	var c missingRefCollector
	if cat.goT.has || cat.pyT.has {
		c.addMatches(cleaned, pascalTestSymRe, func(s string) bool { return cat.goT.syms[s] || cat.pyT.syms[s] })
	}
	if cat.pyT.has || cat.rustT.has {
		c.addMatches(cleaned, snakeTestSymRe, func(s string) bool { return cat.pyT.syms[s] || cat.rustT.syms[s] })
	}
	if cat.jsT.has {
		c.addMatches(cleaned, camelTestSymRe, func(s string) bool { return cat.jsT.syms[s] })
	}
	if cat.rustT.has {
		c.addMissingCargo(cleaned, cat.rustT.syms)
	}
	return c.refs
}

func hasAnyTestCandidate(proof string) bool {
	return pascalTestSymRe.MatchString(proof) || snakeTestSymRe.MatchString(proof) ||
		camelTestSymRe.MatchString(proof) || cargoTestCmdRe.MatchString(proof)
}

func cargoMissingSym(tail string, syms map[string]bool) string {
	fields := strings.Fields(tail)
	for i := 0; i < len(fields); i++ {
		tok := strings.Trim(fields[i], "'\"`")
		if tok == "--" {
			return ""
		}
		if strings.HasPrefix(tok, "-") {
			if rustFilterFlag[tok] {
				i++
			}
			continue
		}
		if isRustTestTarget(tok) && !matchesRustSym(tok, syms) {
			return tok
		}
		return ""
	}
	return ""
}

func isRustTestTarget(tok string) bool {
	return tok != "" && !strings.Contains(tok, "/") && strings.ContainsAny(tok, "_:")
}

func matchesRustSym(target string, syms map[string]bool) bool {
	if i := strings.LastIndex(target, "::"); i >= 0 {
		target = target[i+2:]
	}
	for sym := range syms {
		if sym == target || strings.Contains(sym, target) {
			return true
		}
	}
	return false
}
