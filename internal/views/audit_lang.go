package views

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

type proofCatalog struct {
	goT   langTests
	pyT   langTests
	rustT langTests
	jsT   langTests
}

func collectProofCatalog(dir string) proofCatalog {
	var cat proofCatalog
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
		cat.scanFile(path, d.Name())
		return nil
	})
	return cat
}

func (c *proofCatalog) scanFile(path, name string) {
	switch {
	case strings.HasSuffix(name, "_test.go"):
		c.goT.has = true
		scanFileLines(path, &c.goT, goTestDeclRe)
	case isPythonTestFile(name):
		c.pyT.has = true
		scanFileLines(path, &c.pyT, pyTestFuncRe, pyTestClassRe)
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

func scanFileLines(path string, dst *langTests, res ...*regexp.Regexp) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G703
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		for _, re := range res {
			if m := re.FindStringSubmatch(line); m != nil {
				dst.add(m[1])
			}
		}
	}
}

func scanRustTestFile(path, name string, dst *langTests) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G703
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	if strings.HasSuffix(name, "_test.rs") || strings.Contains(filepath.ToSlash(path), "/tests/") {
		dst.has = true
	}
	pendingTest := false
	sc := bufio.NewScanner(f)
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

func missingTestSymbol(proof string, ps *proofScanner) bool {
	cleaned := codeFileRefRe.ReplaceAllString(proof, " ")
	if !hasAnyTestCandidate(cleaned) {
		return false
	}
	cat := ps.tests()
	return missingPascalSym(cleaned, cat) || missingSnakeSym(cleaned, cat) || missingCamelSym(cleaned, cat) || missingCargoTarget(cleaned, cat)
}

func hasAnyTestCandidate(proof string) bool {
	return pascalTestSymRe.MatchString(proof) || snakeTestSymRe.MatchString(proof) ||
		camelTestSymRe.MatchString(proof) || cargoTestCmdRe.MatchString(proof)
}

func missingPascalSym(proof string, cat proofCatalog) bool {
	if !cat.goT.has && !cat.pyT.has {
		return false
	}
	for _, sym := range pascalTestSymRe.FindAllString(proof, -1) {
		if !cat.goT.syms[sym] && !cat.pyT.syms[sym] {
			return true
		}
	}
	return false
}

func missingSnakeSym(proof string, cat proofCatalog) bool {
	if !cat.pyT.has && !cat.rustT.has {
		return false
	}
	for _, sym := range snakeTestSymRe.FindAllString(proof, -1) {
		if !cat.pyT.syms[sym] && !cat.rustT.syms[sym] {
			return true
		}
	}
	return false
}

func missingCamelSym(proof string, cat proofCatalog) bool {
	if !cat.jsT.has {
		return false
	}
	for _, sym := range camelTestSymRe.FindAllString(proof, -1) {
		if !cat.jsT.syms[sym] {
			return true
		}
	}
	return false
}

func missingCargoTarget(proof string, cat proofCatalog) bool {
	if !cat.rustT.has {
		return false
	}
	for _, m := range cargoTestCmdRe.FindAllStringSubmatch(proof, -1) {
		if cargoArgsMissingSym(m[1], cat.rustT.syms) {
			return true
		}
	}
	return false
}

func cargoArgsMissingSym(tail string, syms map[string]bool) bool {
	fields := strings.Fields(tail)
	for i := 0; i < len(fields); i++ {
		tok := strings.Trim(fields[i], "'\"`")
		if tok == "--" {
			return false
		}
		if strings.HasPrefix(tok, "-") {
			if rustFilterFlag[tok] {
				i++
			}
			continue
		}
		return isRustTestTarget(tok) && !matchesRustSym(tok, syms)
	}
	return false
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
