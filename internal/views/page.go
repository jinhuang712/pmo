package views

import (
	"embed"
	"encoding/json"
	"html"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/render"
)

// pageFiles are the page: index.html, and the styles and the code that it names.
//
//go:embed assets
var pageFiles embed.FS

// PageInput is what the page shows besides the items.
type PageInput struct {
	Project string
	Dir     string // the folder of the store, where the files of the items are
	OutDir  string // the folder where the dashboard page is written, when outside Dir
	Now     time.Time
	Stamp   string                    // what the page shows, as Stamp names it
	Times   map[string]*history.Times // when each item changed, by ID; nil outside git
	History HistorySource             // the same acceptance history used by the delivery check
	Held    Held                      // historical file names for checking proof references
	I18n    *PageI18n                 // optional dashboard translation catalog baked into the page
}

// pageData is everything the page shows. It is written into the page as JSON, and the page builds itself from it.
type pageData struct {
	Project   string     `json:"project"`
	Generated string     `json:"generated"`
	BaseHref  string     `json:"baseHref,omitempty"`
	Preset    pagePreset `json:"preset"`
	Items     []pageItem `json:"items"`
	// The pictures that the bodies show, by their path from the store.
	Pictures     map[string]string `json:"pictures"`
	I18n         *PageI18n         `json:"i18n,omitempty"`
	DesignBase   []string          `json:"designBase,omitempty"`
	PrototypeDir string            `json:"prototypeDir,omitempty"`
}

type pagePreset struct {
	Statuses   []pageStatus `json:"statuses"`
	Kinds      []pageKind   `json:"kinds"`
	Priorities []string     `json:"priorities"`
	Classes    []string     `json:"classes"`
	Plain      string       `json:"plainClass"` // the class that an item with none counts as
	Efforts    []string     `json:"efforts"`
	ClassKinds []string     `json:"classKinds"`
	Phases     []string     `json:"phases"`
	LinkTypes  []pageLink   `json:"linkTypes"`
}

type pageStatus struct {
	Name   string `json:"name"`
	Closed bool   `json:"closed"`
	Side   bool   `json:"side"`
}

type pageKind struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type pageLink struct {
	Name    string `json:"name"`
	Inverse string `json:"inverse"`
}

type pageItem struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Status   string `json:"status"`
	From     string `json:"from"`
	Phase    string `json:"phase,omitempty"`  // of a checkpoint
	Active   bool   `json:"active,omitempty"` // checkpoint or its work in progress
	Seq      int    `json:"seq,omitempty"`    // the step of an open checkpoint on the one road of the project, as Sequence gives it
	Proof    string `json:"proof"`
	Note     string `json:"note,omitempty"`
	Priority string `json:"priority"`
	Class    string `json:"class"`
	Effort   string `json:"effort"`
	Target   string `json:"target,omitempty"`
	Value    string `json:"value,omitempty"`
	Result   string `json:"result,omitempty"`
	// Never says that pmo never knows the item done, such as a decision, so a link that asks for it to be done is a
	// reference. Done says that an item that completes is done: an eval whose result passes, any other at the done
	// status. Holds says that the item holds back what it blocks. The page reads them as the CLI does.
	Never bool `json:"never,omitempty"`
	Done  bool `json:"done,omitempty"`
	Holds bool `json:"holds,omitempty"`
	// Checkpoints are those that the item stands under when the page groups by checkpoint, by the rule of the fact
	// owner, so that the page and the CLI cannot read it apart.
	Checkpoints []string `json:"checkpoints,omitempty"`
	Subwork     bool     `json:"subwork,omitempty"` // open work placed through an ancestor
	// Replaced says what replaced a decision or a design rule, and which guidance is current now, as the CLI says it.
	Replaced *index.Replaced `json:"replaced,omitempty"`
	// Direct decisions already have an edge. The rest of the applicable
	// guidance comes from the same context as the agent's first read.
	Inherited []pageGuide `json:"inherited,omitempty"`
	Rules     []pageGuide `json:"rules,omitempty"`
	// Waits is, for an open checkpoint, milestone or release that waits for something open, what it waits for.
	Waits *OpenWaits `json:"waits,omitempty"`
	// Inferred waits complement the explicit links. No stop occurs twice.
	ByPlace    []string      `json:"by_place,omitempty"`
	ByShipment []string      `json:"by_shipment,omitempty"`
	Delivery   *pageDelivery `json:"delivery,omitempty"`
	Tags       []string      `json:"tags"`
	Scopes     []string      `json:"scopes,omitempty"`
	On         []string      `json:"on,omitempty"`
	Parent     string        `json:"parent"`
	Module     string        `json:"module"`
	Number     string        `json:"number"`
	Path       string        `json:"path"`
	Body       string        `json:"body"`
	Links      []pageEdge    `json:"links"`
	Was        []string      `json:"was"`
	Files      []pageFile    `json:"files"`
	Time       *pageTime     `json:"time,omitempty"`
	// The pictures in the body: the path of each one, by the address the body has for it.
	Pictures map[string]string `json:"pictures,omitempty"`
}

type pageEdge struct {
	Type     string        `json:"type"`
	Target   string        `json:"target"`
	Result   string        `json:"result,omitempty"`
	Trigger  string        `json:"trigger,omitempty"`
	Step     string        `json:"step,omitempty"`
	Accepted *EvalEvidence `json:"accepted,omitempty"`
}

// pageTime is when an item was added, last changed and came to each status, in seconds.
type pageTime struct {
	Added   int64    `json:"added,omitempty"`
	Changed int64    `json:"changed"`
	Moves   [][2]any `json:"moves"`
	// Initial says that the first commit of the store brought the item in: that commit is the day the project came
	// to pmo, and not the day the item was added or came to its first status, as history and the facts of a list read it.
	Initial bool `json:"initial,omitempty"`
}

// pageParts finds the tags of index.html that name a style or a script of the page.
var pageParts = regexp.MustCompile(`<link rel="stylesheet" href="([a-z]+\.css)">|<script src="([a-z]+\.js)"></script>`)

// Page makes the page: one file with its style, its code and its data, which loads nothing from a network.
// Everything that comes from the store is data, and the page puts it in as text.
func Page(x *index.Index, p *preset.Preset, in PageInput) ([]byte, error) {
	data, err := makePageData(x, p, in)
	if err != nil {
		return nil, err
	}
	// json.Marshal writes < > and & as \u003c \u003e and \u0026, so that no text in the data can end the script.
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	shell, err := pageShell()
	if err != nil {
		return nil, err
	}
	lang := "en"
	if in.I18n != nil && in.I18n.Lang != "" {
		lang = in.I18n.Lang
	}
	out := strings.Replace(shell, "{{LANG}}", html.EscapeString(lang), 1)
	out = strings.Replace(out, "{{STAMP}}", in.Stamp+" "+strconv.FormatInt(in.Now.UnixNano(), 10), 1)
	out = strings.Replace(out, "{{TITLE}}", html.EscapeString(in.Project+" · pmo"), 1)
	// The data holds every picture, so it is put in once and not copied along with each of the others.
	before, after, _ := strings.Cut(out, "{{DATA}}")
	return slices.Concat([]byte(before), raw, []byte(after)), nil
}

// pageShell is the page without its data: index.html with each style and script written in the place of its tag.
func pageShell() (string, error) {
	index, err := pageFiles.ReadFile("assets/index.html")
	if err != nil {
		return "", err
	}
	var failed error
	out := pageParts.ReplaceAllStringFunc(string(index), func(tag string) string {
		m := pageParts.FindStringSubmatch(tag)
		name, element := m[1], "style"
		if name == "" {
			name, element = m[2], "script"
		}
		text, err := pageFiles.ReadFile("assets/" + name)
		if err != nil {
			failed = err
		}
		return "<" + element + ">\n" + string(text) + "</" + element + ">"
	})
	return out, failed
}

func makePageData(x *index.Index, p *preset.Preset, in PageInput) (*pageData, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	bodies, err := x.Bodies()
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	d := &pageData{
		Project: in.Project, Generated: in.Now.Format("2006-01-02 15:04"), BaseHref: pageBaseHref(in.Dir, in.OutDir), Preset: presetData(p), I18n: in.I18n,
		DesignBase: x.DesignBases(), PrototypeDir: x.PrototypeDir(), Items: make([]pageItem, 0, len(rows)),
	}
	releases := in.startReleaseChecks(p, rows)
	road := newRoad(p, rows, links)
	in.History = MemoHistory(in.History)
	ev := newEvidenceCache(x, p, road, in.History)
	ev.preloadPage(links)
	edges, seq := road.pageEdges(links, ev), road.stepsOf(rows)
	album, folders := &album{dir: in.Dir, shown: map[string]string{}}, foldersOf(rows, render.Places(x, p, rows))
	d.Pictures = album.shown
	groups := road.featureGroupIDs(rows)
	for _, r := range rows {
		it := pageItem{
			ID: r.ID, Kind: r.Kind, Title: r.Title, Summary: r.Summary, Status: r.Status, From: r.From, Proof: r.Proof, Note: r.Note, Priority: r.Priority,
			Class: r.Class, Effort: r.Effort, Target: r.Target, Value: r.Value, Result: r.Result, Tags: nonNil(r.Tags), Scopes: r.Scopes, On: r.On, Parent: r.EParent, Module: r.Module, Number: r.NumberOrMark(),
			Path: r.Path, Body: bodies[r.ID], Links: nonNil(edges[r.ID]), Was: []string{}, Files: album.files(r.Files, r.FileRoles), Time: timeOf(in.Times[r.ID]),
			Pictures: album.inBody(bodies[r.ID], folders[r.ID]),
		}
		road.stamp(&it, r, p, seq, groups)
		d.Items = append(d.Items, it)
	}
	d.fillGuidance(road, rows, links)
	if err := fillWaits(x, p, rows, d); err != nil {
		return nil, err
	}
	if err := releases.fill(x, p, in.History, d); err != nil {
		return nil, err
	}
	return d, fillWas(x, d)
}

type pageGuide struct {
	ID  string `json:"id"`
	Via string `json:"via"`
}

// Build the decision index once and only compare work against design rules.
func (d *pageData) fillGuidance(r *road, rows []index.Row, links []index.LinkRow) {
	b := contextBuilder{r: r, links: links}
	for _, row := range rows {
		if k, ok := r.p.Kind(row.Kind); ok && k.Rule {
			b.rows = append(b.rows, row)
		}
	}
	shapedBy := b.shapedBy()
	for i := range d.Items {
		it := &d.Items[i]
		if it.Status != "" {
			b.id = it.ID
			it.guidance(b, shapedBy)
		}
	}
}

func (it *pageItem) guidance(b contextBuilder, shapedBy map[string][]string) {
	seen := map[string]bool{}
	for _, d := range b.decisions(shapedBy) {
		if d.Via != it.ID && !seen[d.ID] {
			it.Inherited = append(it.Inherited, pageGuide{ID: d.ID, Via: d.Via})
		}
		seen[d.ID] = true
	}
	scopes := b.scopes()
	for _, r := range b.rows {
		if _, via := ruleMatch(r, scopes, it.Module); via != "" {
			it.Rules = append(it.Rules, pageGuide{ID: r.ID, Via: via})
		}
	}
}

// stamp gives a page item what the road says of it, as the CLI reads it.
func (r *road) stamp(it *pageItem, row index.Row, p *preset.Preset, seq map[string]int, groups map[string]bool) {
	if row.Kind == p.CheckpointKind() {
		it.Phase, it.Seq = r.phase(row), seq[row.ID]
		it.Active = r.isActiveCheckpoint(row)
	}
	it.Never, it.Holds, it.Checkpoints = !r.completes(row), r.holds(row.ID), r.standsUnder(row, groups)
	it.Subwork = len(it.Checkpoints) > 0 && len(r.in[row.ID]) == 0 && !p.IsClosed(row.Status)
	it.Done = !it.Never && r.isDone(row)
	it.ByPlace = r.waitsOnlyFor(row.ID, WaitPlace)
	if len(r.ships[row.ID]) != 0 {
		it.ByShipment = r.waitsOnlyFor(row.ID, WaitShipped)
	}
	if rp, ok := r.replaced[row.ID]; ok {
		it.Replaced = &rp
	}
}

func pageBaseHref(dir, outDir string) string {
	if dir == "" || outDir == "" {
		return ""
	}
	rel, err := filepath.Rel(resolveDir(outDir), resolveDir(dir))
	if err != nil || rel == "." || rel == "" {
		return ""
	}
	return filepath.ToSlash(rel) + "/"
}

func resolveDir(p string) string {
	clean := filepath.Clean(p)
	if realPath, err := filepath.EvalSymlinks(clean); err == nil {
		return realPath
	}
	parent := filepath.Dir(clean)
	if parent == clean {
		return clean
	}
	return filepath.Join(resolveDir(parent), filepath.Base(clean))
}

// pageEdges lists the links of each item, with what a checkpoint delivers in the order of its work.
func (r *road) pageEdges(links []index.LinkRow, ev *evidenceCache) map[string][]pageEdge {
	edges := map[string][]pageEdge{}
	for _, l := range links {
		if l.Type != r.p.DeliveryLink {
			edges[l.Src] = append(edges[l.Src], pageEdge{Type: l.Type, Target: l.Dst, Result: l.Result, Trigger: l.Trigger, Step: l.Step, Accepted: r.edgeAccepted(l, ev)})
		}
	}
	for src := range r.out {
		for _, dst := range r.deliveryOrder(src) {
			edges[src] = append(edges[src], pageEdge{Type: r.p.DeliveryLink, Target: dst, Step: r.at[[2]string{src, dst}]})
		}
	}
	return edges
}

func (r *road) edgeAccepted(l index.LinkRow, ev *evidenceCache) *EvalEvidence {
	if l.Type != r.p.PassLink || ev == nil {
		return nil
	}
	dst, ok := r.byID[l.Dst]
	if !ok || !isEvalKind(r.p, dst.Kind) {
		return nil
	}
	if itemEv := ev.evalEvidenceFor(r.byID[l.Src], l.Result, dst); itemEv.Show() {
		return &itemEv
	}
	return nil
}

// foldersOf gives the folder of the doc that each item is written in, from the file that holds it. An item that no
// written doc holds takes the folder of the one it sits under, which comes before it.
func foldersOf(rows []index.Row, places map[string]string) map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		out[r.ID] = out[r.EParent]
		switch {
		case places[r.ID] != "":
			out[r.ID] = path.Dir(places[r.ID])
		case r.Path == "":
		case r.Kind == "module":
			out[r.ID] = r.Path
		default:
			out[r.ID] = path.Dir(r.Path)
		}
	}
	return out
}

func timeOf(t *history.Times) *pageTime {
	if t == nil {
		return nil
	}
	out := &pageTime{Added: t.Added, Changed: t.Changed, Moves: [][2]any{}, Initial: t.Initial}
	for _, m := range t.Moves {
		out.Moves = append(out.Moves, [2]any{m.Status, m.At})
	}
	return out
}

func fillWas(x *index.Index, d *pageData) error {
	for i := range d.Items {
		was, err := x.Was(d.Items[i].ID)
		if err != nil {
			return err
		}
		if len(was) > 0 {
			d.Items[i].Was = was
		}
	}
	return nil
}

func presetData(p *preset.Preset) pagePreset {
	d := pagePreset{Priorities: p.Priorities, Classes: p.Classes, Plain: p.DefaultClass, Efforts: p.Efforts, ClassKinds: p.ClassKinds(), Phases: Phases}
	for _, s := range p.Statuses {
		d.Statuses = append(d.Statuses, pageStatus{Name: s.Name, Closed: s.Closed, Side: s.Side})
	}
	for _, k := range p.Kinds {
		d.Kinds = append(d.Kinds, pageKind{Name: k.Name, Role: string(k.Role)})
	}
	for _, l := range p.LinkTypes {
		d.LinkTypes = append(d.LinkTypes, pageLink{Name: l.Name, Inverse: l.Inverse})
	}
	return d
}

// nonNil gives an empty list for none, since the page expects a list.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
