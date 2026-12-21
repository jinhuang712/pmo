package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	cueText         = "reply to humans in plain titles"
	failedPrefix    = "pmo: failed:"
	hintPrefix      = "pmo: hint:"
	idMinRunes      = 14
	idMinHyphens    = 2
	nextCallsWindow = 10
	keyWidthRunes   = 70
)

var (
	commandList = []string{
		"add", "set", "edit", "import", "rename", "move", "order", "plan", "link", "unlink",
		"merge", "tag", "untag", "attach", "detach", "rm", "batch", "show", "list", "tree",
		"find", "history", "diff", "summary", "dashboard", "render", "docs", "uiux", "init",
		"check", "conflicts", "upgrade", "text", "replace", "version", "skills", "help",
	}
	knownCommands = func() map[string]bool {
		m := make(map[string]bool, len(commandList))
		for _, c := range commandList {
			m[c] = true
		}
		return m
	}()

	globalFlagsPattern = `(?:\s+(?:-C\s+\S+|--json|--no-ids))*`
	callRe             = regexp.MustCompile(`\Apmo(` + globalFlagsPattern + `)\s+(` + strings.Join(commandList, "|") + `)\b`)
	looseRe            = regexp.MustCompile(`\Apmo` + globalFlagsPattern + `\s+([a-z][a-z-]*)`)
	showInvRe          = regexp.MustCompile(`\Apmo` + globalFlagsPattern + `\s+show\s(.*)`)
	addRe              = regexp.MustCompile(`\Apmo` + globalFlagsPattern + `\s+add\s+([a-z]+)`)
	endRe              = regexp.MustCompile(`;|\n|` + "`" + `|&&|\|\|`)
	selectRe           = regexp.MustCompile(`--select\s+(\S+)`)
	stderrNullRe       = regexp.MustCompile(`2>\s*/dev/null`)
	idWordRe           = regexp.MustCompile(`^[a-z0-9][a-z0-9-]+$`)
	quotedRe           = regexp.MustCompile(`\\?"[^"]*"`)
	digitsRe           = regexp.MustCompile(`\d+`)
	cueAloneRe         = regexp.MustCompile(`^pmo: hint: reply to humans in plain titles \(no IDs/CLI\)\\?$`)
	commandInReplyRe   = regexp.MustCompile(`\bpmo\s+(` + strings.Join(commandList, "|") + `)\b|project\.pmo`)

	showValueFlags = map[string]bool{
		"-C": true, "--C": true, "--select": true, "-select": true, "--at": true, "-at": true, "--page": true, "-page": true,
	}

	pipeKinds = map[string]string{
		"head":    "cut",
		"tail":    "cut",
		"sed":     "cut",
		"cut":     "cut",
		"awk":     "cut",
		"grep":    "searched",
		"rg":      "searched",
		"python3": "sliced",
	}

	followedRules = []followRule{
		{key: "unplanned open", act: regexp.MustCompile(`pmo[^;\n]*\s(plan\s|list[^;\n]*--owner :none)`)},
		{key: "rule/doc updated", act: regexp.MustCompile(`pmo[^;\n]*\sadd\s+(decision|issue|bug)`)},
		{key: "spotted a gap", act: regexp.MustCompile(`pmo[^;\n]*\sadd\s+(issue|bug|feature)`)},
		{key: "unplanned item", act: regexp.MustCompile(`pmo[^;\n]*\splan\s`)},
	}
)

type followRule struct {
	key string
	act *regexp.Regexp
}

type sessionItem struct {
	session string
	item    string
}

// tally holds every count gathered across a run over agent sessions.
type tally struct {
	sessions      int
	withPMO       int
	shell         int
	calls         int
	failedLines   int
	failedCalls   int
	thrown        int
	plain         int
	hints         int
	withCue       int
	cueAlone      int
	replies       int
	leaks         int
	commandsShown int

	command   map[string]int
	noCommand map[string]int
	added     map[string]int
	failure   map[string]int
	hint      map[string]int
	reads     map[string]int
	asked     map[string]int
	readOf    map[sessionItem]int
	seen      map[string]int
	acted     map[string]int
}

func newTally() *tally {
	return &tally{
		command:   make(map[string]int),
		noCommand: make(map[string]int),
		added:     make(map[string]int),
		failure:   make(map[string]int),
		hint:      make(map[string]int),
		reads:     make(map[string]int),
		asked:     make(map[string]int),
		readOf:    make(map[sessionItem]int),
		seen:      make(map[string]int),
		acted:     make(map[string]int),
	}
}

func isBoundaryBefore(s string, pos int) bool {
	if pos == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:pos])
	return r != '/' && r != '.' && r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

func shiftIndices(indices []int, offset int) []int {
	shifted := make([]int, len(indices))
	for i, v := range indices {
		if v >= 0 {
			shifted[i] = offset + v
		} else {
			shifted[i] = -1
		}
	}
	return shifted
}

func findPMOMatches(re *regexp.Regexp, s string) [][]int {
	var matches [][]int
	for offset := 0; offset < len(s); {
		idx := strings.Index(s[offset:], "pmo")
		if idx < 0 {
			break
		}
		pos := offset + idx
		m := matchPMOAt(re, s, pos)
		if m == nil {
			offset = pos + len("pmo")
			continue
		}
		matches = append(matches, shiftIndices(m, pos))
		offset = pos + max(m[1], 1)
	}
	return matches
}

func matchPMOAt(re *regexp.Regexp, s string, pos int) []int {
	if !isBoundaryBefore(s, pos) {
		return nil
	}
	return re.FindStringSubmatchIndex(s[pos:])
}

func hasPMOMatch(re *regexp.Regexp, s string) bool {
	for offset := 0; offset < len(s); {
		idx := strings.Index(s[offset:], "pmo")
		if idx < 0 {
			return false
		}
		pos := offset + idx
		if isBoundaryBefore(s, pos) && re.MatchString(s[pos:]) {
			return true
		}
		offset = pos + len("pmo")
	}
	return false
}

// invocations splits one shell input into individual pmo calls, keeping pipes and redirects attached to each call.
func invocations(text string) []string {
	matches := findPMOMatches(callRe, text)
	out := make([]string, 0, len(matches))
	for i, m := range matches {
		end := len(text)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		seg := text[m[0]:end]
		if loc := endRe.FindStringIndex(seg); loc != nil {
			seg = seg[:loc[0]]
		}
		out = append(out, seg)
	}
	return out
}

// howRead classifies what a pmo show invocation requested and how its output was post-processed.
func howRead(call string) (string, string) {
	head, rest, _ := strings.Cut(call, "|")
	what := "default"
	if strings.Contains(head, "--bone") {
		what = "bone"
	} else if strings.Contains(head, "--whole") {
		what = "whole"
	}
	if what != "bone" {
		if m := selectRe.FindStringSubmatch(head); m != nil {
			if strings.Contains(m[1], "body") {
				what = "the body"
			} else {
				what = "fields"
			}
		}
	}
	first := ""
	if fields := strings.Fields(rest); len(fields) > 0 {
		first = fields[0]
	}
	how, ok := pipeKinds[first]
	if !ok {
		how = "as printed"
	}
	return what, how
}

func countInput(t *tally, session, text string) {
	countCommandWords(t, text)
	countInvocations(t, text)
	countShowCalls(t, session, text)
}

func countCommandWords(t *tally, text string) {
	for _, m := range findPMOMatches(looseRe, text) {
		word := text[m[2]:m[3]]
		if knownCommands[word] {
			t.command[word]++
		} else {
			t.noCommand[word]++
		}
	}
	for _, m := range findPMOMatches(addRe, text) {
		t.added[text[m[2]:m[3]]]++
	}
}

func countInvocations(t *tally, text string) {
	for _, call := range invocations(text) {
		t.calls++
		if stderrNullRe.MatchString(call) {
			t.thrown++
		}
		beforePipe, _, _ := strings.Cut(call, "|")
		if strings.Contains(beforePipe, "--no-ids") {
			t.plain++
		}
	}
}

func countShowCalls(t *tally, session, text string) {
	for _, call := range invocations(text) {
		m := showInvRe.FindStringSubmatchIndex(call)
		if m == nil {
			continue
		}
		what, how := howRead(call)
		t.reads[how]++
		t.asked[what+", "+how]++
		countShownItems(t, session, call[m[2]:m[3]])
	}
}

func countShownItems(t *tally, session, rawArgs string) {
	args, _, _ := strings.Cut(rawArgs, "|")
	words := strings.Fields(args)
	for i := 0; i < len(words); i++ {
		word := words[i]
		if showValueFlags[word] {
			i++
			continue
		}
		if strings.HasPrefix(word, "-") {
			continue
		}
		if idWordRe.MatchString(word) && word != "title" && word != "body" && word != "summary" {
			t.readOf[sessionItem{session: session, item: word}]++
		}
	}
}

func afterPrefixSpace(line, prefix string) string {
	if len(line) <= len(prefix)+1 {
		return ""
	}
	return line[len(prefix)+1:]
}

func truncateRunes(s string, maxRunes int) string {
	count := 0
	for idx := range s {
		if count == maxRunes {
			return s[:idx]
		}
		count++
	}
	return s
}

func countOutput(t *tally, out string) {
	failedInCall := 0
	for raw := range strings.SplitSeq(out, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, failedPrefix) {
			failedInCall++
			recordFailureLine(t, line)
		}
		if strings.HasPrefix(line, hintPrefix) {
			recordHintLine(t, line)
		}
	}
	if failedInCall > 0 {
		t.failedLines += failedInCall
		t.failedCalls++
	}
}

func recordFailureLine(t *tally, line string) {
	key := truncateRunes(quotedRe.ReplaceAllString(afterPrefixSpace(line, failedPrefix), "<name>"), keyWidthRunes)
	t.failure[key]++
}

func recordHintLine(t *tally, line string) {
	t.hints++
	if strings.Contains(line, cueText) {
		t.withCue++
	}
	if cueAloneRe.MatchString(line) {
		t.cueAlone++
	}
	key := truncateRunes(digitsRe.ReplaceAllString(afterPrefixSpace(line, hintPrefix), "N"), keyWidthRunes)
	t.hint[key]++
}

// countSession adds one session's calls, hint follow-through, and final replies to t.
func countSession(t *tally, session string, calls []shellCall, replies, ids []string) {
	if len(calls) > 0 {
		t.withPMO++
	}
	t.shell += len(calls)
	for i, c := range calls {
		countInput(t, session, c.input)
		countOutput(t, c.output)
		countFollowThrough(t, c.output, calls[i+1:min(len(calls), i+1+nextCallsWindow)])
	}
	countReplies(t, replies, ids)
}

func countFollowThrough(t *tally, out string, laterCalls []shellCall) {
	for _, rule := range followedRules {
		if !strings.Contains(out, rule.key) {
			continue
		}
		t.seen[rule.key]++
		if anyInputMatches(laterCalls, rule.act) {
			t.acted[rule.key]++
		}
	}
}

func anyInputMatches(calls []shellCall, re *regexp.Regexp) bool {
	for _, c := range calls {
		if re.MatchString(c.input) {
			return true
		}
	}
	return false
}

func countReplies(t *tally, replies, ids []string) {
	for _, text := range replies {
		t.replies++
		if containsAny(text, ids) {
			t.leaks++
		}
		if commandInReplyRe.MatchString(text) {
			t.commandsShown++
		}
	}
}

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// filterLeakIDs keeps IDs long and structured enough not to collide with plain prose words.
func filterLeakIDs(rows []struct {
	ID string `json:"id"`
}, into map[string]struct{},
) {
	for _, r := range rows {
		if utf8.RuneCountInString(r.ID) >= idMinRunes && strings.Count(r.ID, "-") >= idMinHyphens {
			into[r.ID] = struct{}{}
		}
	}
}
