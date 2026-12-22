package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// pmoText is an estimate of tokens that pmo put before the model. An agent often runs pmo and other commands in one
// call, whose output does not say which of them wrote what. So most counts all of such a call and least none of it.
// Splitting it by the number of commands would be wrong: a command of pmo prints several times what another does.
type pmoText struct{ most, least float64 }

func (p pmoText) plus(o pmoText) pmoText {
	return pmoText{most: p.most + o.most, least: p.least + o.least}
}

// contextRead is what the model read in a window. Every response reads the whole context again, so a text counts at
// each response until the context is compacted, as it does in the usage of the model.
type contextRead struct {
	responses int
	input     float64
	ofPMO     pmoText
	taken     pmoText // the skill of pmo, the calls of it and their output, each once
}

// contextMeter follows one context through a session.
type contextMeter struct {
	open map[string]string // the calls of pmo that wait for their output, by ID
	held pmoText           // what stands in the context now
}

func newContextMeter() *contextMeter {
	return &contextMeter{open: make(map[string]string)}
}

func (m *contextMeter) call(id, input string) {
	if ofPMO(input) {
		m.open[id] = input
	}
}

// answer takes a call and its output into the context, and gives what they added.
func (m *contextMeter) answer(id, output string) pmoText {
	input, ok := m.open[id]
	if !ok {
		return pmoText{}
	}
	delete(m.open, id)
	added := pmoText{most: tokens(input) + tokens(output)}
	if onlyPMO(input) {
		added.least = added.most
	}
	m.held = m.held.plus(added)
	return added
}

// skill takes the text of the skill of pmo into the context, and gives what it added.
func (m *contextMeter) skill(text string) pmoText {
	if !skillRe.MatchString(text) {
		return pmoText{}
	}
	size := tokens(text)
	added := pmoText{most: size, least: size}
	m.held = m.held.plus(added)
	return added
}

func (m *contextMeter) compacted() { m.held = pmoText{} }

func (r *contextRead) response(input float64, held pmoText) {
	r.responses++
	r.input += input
	r.ofPMO = r.ofPMO.plus(pmoText{most: min(held.most, input), least: min(held.least, input)})
}

var (
	skillRe = regexp.MustCompile(`\ABase directory for this skill: \S*/pmo\s`)
	// quietRe matches a command that prints next to nothing.
	quietRe = regexp.MustCompile(`\A\s*(?:(?:cd|echo)\b.*)?\z`)
)

// ofPMO says whether a call runs pmo or reads its skill.
func ofPMO(command string) bool {
	return hasPMOMatch(looseRe, command) || strings.Contains(command, "skills/pmo/")
}

// onlyPMO says whether a call runs nothing but pmo, perhaps through a filter.
func onlyPMO(input string) bool {
	for _, command := range endRe.Split(shellOf(input), -1) {
		if !quietRe.MatchString(command) && !ofPMO(command) {
			return false
		}
	}
	return true
}

// shellOf takes the commands out of a call of Codex that is a script, where they stand between backquotes.
func shellOf(input string) string {
	const quote = "`"
	if !strings.Contains(input, "await ") || strings.Count(input, quote) < 2 {
		return input
	}
	var commands []string
	for i, part := range strings.Split(input, quote) {
		if i%2 == 1 {
			commands = append(commands, part)
		}
	}
	return strings.Join(commands, "\n")
}

const (
	million       = 1e6
	charsPerToken = 4
	firstWideRune = 0x2E80 // Chinese, Japanese and Korean, where a character is about a token
)

// tokens estimates the tokens of a text without the tokenizer of a model, so that both agents are counted alike.
func tokens(s string) float64 {
	wide, other := 0, 0
	for _, r := range s {
		if r >= firstWideRune {
			wide++
		} else {
			other++
		}
	}
	return float64(wide) + float64(other)/charsPerToken
}

// formatShare says how much of what the model read came from pmo, over the sessions whose context held any of it.
func formatShare(reads []contextRead) []string {
	var sum contextRead
	taken := make([]float64, 0, len(reads))
	for _, r := range reads {
		sum.responses += r.responses
		sum.input += r.input
		sum.ofPMO = sum.ofPMO.plus(r.ofPMO)
		taken = append(taken, r.taken.most)
	}
	if sum.input == 0 {
		return []string{"", "what the model read of pmo: nothing that the logs tell"}
	}
	slices.Sort(taken)
	return []string{
		"",
		fmt.Sprintf("what the model read in the %d sessions that held text of pmo: %d responses, %.1f million tokens with the cache", len(reads), sum.responses, sum.input/million),
		fmt.Sprintf("  %5.2f%%  at most came from pmo, with all output of a call that ran it", percentScale*sum.ofPMO.most/sum.input),
		fmt.Sprintf("  %5.2f%%  at least, from its skill and the calls that ran nothing else", percentScale*sum.ofPMO.least/sum.input),
		fmt.Sprintf("  a session took in at most %.0f tokens of pmo in the middle and %.0f at the top, by an estimate", taken[len(taken)/2], taken[len(taken)-1]),
	}
}
