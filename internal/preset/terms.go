package preset

import "slices"

// Fact says how pmo comes to know what a term names.
type Fact string

const (
	// Recorded is a fact that someone wrote: a kind, a field or a link.
	Recorded Fact = "recorded"
	// Derived is a fact that pmo works out from what was recorded, each time it is asked.
	Derived Fact = "derived"
	// Judgement is a fact that no rule of pmo decides: a person or an agent weighs it.
	Judgement Fact = "judgement"
)

// Term is a word an agent meets in pmo: what it means, what it is not, how pmo knows it, the commands that work on
// it and how the store keeps it. Help prints it, so that an agent learns the boundary of a word before it records
// something under it. A term says what pmo does today.
type Term struct {
	Name string
	// Group is the part of the project the term belongs to, one of TermGroups, from the largest part to the smallest.
	Group string
	Fact  Fact
	// Source points at where pmo keeps the fact or works it out, without saying the rule again.
	Source string
	// Means says what the word names, in one sentence.
	Means string
	// Not is the word it is most often taken for, and how to tell the two apart.
	Not string
	// Commands are the commands that work on it most often.
	Commands []string
	// Stored is how the store keeps it, in the text form that `pmo text` prints; lines are parted by \n.
	Stored string
}

// TermGroups are the parts of the vocabulary, in the order help lists them: from the project down to one field.
var TermGroups = []string{"project", "work", "road", "goals", "knowledge", "docs", "relations", "fields", "derived", "judgement"}

// Term finds a term by its name.
func (p *Preset) Term(name string) (Term, bool) {
	at := slices.IndexFunc(p.Terms, func(t Term) bool { return t.Name == name })
	if at < 0 {
		return Term{}, false
	}
	return p.Terms[at], true
}

// termsV1 is the vocabulary of the preset of version 1, from the project down to one field.
var termsV1 = slices.Concat(projectTerms, workTerms, roadTerms, goalTerms, knowledgeTerms, docTerms, relationTerms, fieldTerms, itemFieldTerms, derivedTerms)
