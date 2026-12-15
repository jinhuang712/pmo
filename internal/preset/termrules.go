package preset

import (
	"fmt"
	"slices"
	"strings"
)

// TermOf finds the term a word names: a term by its name, or the field or the link whose value the word is, such as
// verified for status or blocks for link. For a value it also says which value of which term the word is.
func (p *Preset) TermOf(word string) (t Term, valueOf string, ok bool) {
	if t, ok := p.Term(word); ok {
		return t, "", true
	}
	name := p.valueOf(word)
	if name == "" {
		return Term{}, "", false
	}
	t, ok = p.Term(name)
	return t, name, ok
}

// valueOf names the field or the link a word is a value of, or "" for none.
func (p *Preset) valueOf(word string) string {
	switch {
	case slices.ContainsFunc(p.Statuses, func(s Status) bool { return s.Name == word }):
		return "status"
	case slices.Contains(p.Priorities, word):
		return "priority"
	case slices.Contains(p.Efforts, word):
		return "effort"
	case slices.Contains(p.AllClasses(), word):
		return "class"
	case slices.Contains(p.Results, word):
		return "result"
	case slices.Contains(p.FileRoles, word):
		return "file"
	case word == "owned-by":
		return "owns"
	case slices.ContainsFunc(p.LinkTypes, func(l LinkType) bool { return l.Name == word || l.Inverse == word }):
		return "link"
	}
	return ""
}

// TermRules says what the preset rules of a term: where an item of a kind may sit, what each type of link joins, and
// the values a field takes. It is read from the preset each time, so help never says a rule the program does not keep.
func (p *Preset) TermRules(name string) []string {
	if k, ok := p.Kind(name); ok {
		return []string{k.SitRule()}
	}
	switch name {
	case "link":
		out := make([]string, len(p.LinkTypes))
		for i, l := range p.LinkTypes {
			out[i] = l.Rule()
		}
		return out
	case "status":
		return p.statusRules()
	case "class":
		return p.classRules()
	case "priority":
		return []string{strings.Join(p.Priorities, ", ")}
	case "effort":
		return []string{strings.Join(p.Efforts, ", ")}
	case "result":
		return []string{fmt.Sprintf("%s; %s passes", strings.Join(p.Results, ", "), p.Results[0])}
	case "file":
		return []string{"roles: " + strings.Join(p.FileRoles, ", ")}
	}
	return nil
}

// statusRules says each status with what it means, in order, and which are closed or stand beside the main line.
func (p *Preset) statusRules() []string {
	out := make([]string, len(p.Statuses))
	for i, s := range p.Statuses {
		var marks []string
		if s.Closed {
			marks = append(marks, "closed")
		}
		if s.Side {
			marks = append(marks, "beside the main line")
		}
		out[i] = fmt.Sprintf("%s: %s", s.Name, s.Means)
		if len(marks) > 0 {
			out[i] += " (" + strings.Join(marks, ", ") + ")"
		}
	}
	return out
}

// classRules says which classes each kind takes, and the one that an item with none counts as.
func (p *Preset) classRules() []string {
	var out []string
	for _, k := range p.Kinds {
		if classes := p.ClassesOf(k); len(classes) > 0 {
			out = append(out, fmt.Sprintf("%s: %s", k.Name, strings.Join(classes, ", ")))
		}
	}
	if p.DefaultClass != "" {
		out = append(out, fmt.Sprintf("a %s with no class counts as %s", strings.Join(p.ClassKinds(), " or "), p.DefaultClass))
	}
	for _, k := range p.Kinds {
		if k.DefaultClass != "" {
			out = append(out, fmt.Sprintf("%s %s with no class counts as %s", article(k.Name), k.Name, k.DefaultClass))
		}
	}
	return out
}

// article gives the indefinite article of a word: an before a vowel, else a.
func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}
