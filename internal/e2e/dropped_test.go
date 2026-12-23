package e2e

import (
	"strings"
	"testing"
)

// A result and a proof speak of one value, one target and one round of work. A write that takes one off without being
// asked says so on stdout with the text, which may stand nowhere else yet, and a write that names it says nothing.
func TestAWriteTellsWhichResultAndProofItDropped(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add eval "Speed" --id speed --class threshold --target 50ms
add eval "Share" --id share --class measure
add feature "Tray" --id tray
`, "batch")
	for _, tc := range []struct {
		name, given, change, want string
	}{
		{
			"a new value", `set speed value=30ms result=met proof="run of Monday, 7 sessions"`, "set speed value=20ms",
			`dropped from speed, as its value is new: result met, proof "run of Monday, 7 sessions"`,
		},
		{
			"a new value with its own result", "set speed value=30ms result=met proof=monday", "set speed value=20ms result=met",
			`dropped from speed, as its value is new: proof "monday"`,
		},
		{"a new value with both", "set speed value=30ms result=met proof=monday", "set speed value=20ms result=met proof=tuesday", ""},
		{
			"a new target", "set speed value=30ms result=met proof=monday target=50ms", "set speed target=10ms",
			"dropped from speed, as its target is new: result met",
		},
		{
			"a new target of a measure", "set share value=3% proof=monday target=5%", "set share target=2%",
			`dropped from share, as its target is new: proof "monday"`,
		},
		{
			"work that is open again", "set tray status=verified proof=TestTray", "set tray status=building",
			`dropped from tray, as it is open again: proof "TestTray"`,
		},
		{"a proof taken off by name", "set tray status=verified proof=TestTray", "set tray status=building proof=", ""},
		{"the same value", "set speed value=30ms result=met proof=monday", "set speed value=30ms", ""},
		{"another field", "set speed value=30ms result=met proof=monday", "set speed note=again", ""},
	} {
		p.pmoInOK(tc.given+"\n", "batch")
		out := p.pmoOK(strings.Fields(tc.change)...)
		_, after, _ := strings.Cut(strings.TrimSuffix(out, "\n"), "\n") // the line of the item comes first
		if after != tc.want {
			t.Errorf("%s: said %q after the line of the item, want %q", tc.name, after, tc.want)
		}
	}
}

// A batch tells of every item once it is done, and leaves out what a later line gives again.
func TestABatchTellsOfEveryResultThatIsGoneAtItsEnd(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	const given = `
add eval "One" --id one --class threshold --target 5 --value 4 --result met --proof first
add eval "Two" --id two --class threshold --target 5 --value 4 --result met --proof second
add eval "Three" --id three --class threshold --target 5 --value 4 --result met --proof third
add eval "Four" --id four --class threshold --target 5 --value 4 --result met --proof fourth
add eval "Fourteen" --id fourteen --class threshold --target 5
`
	p.pmoInOK(given, "batch")
	r := p.pmoIn("set one value=3\nset two value=3\nset three value=3\nset four value=3\n"+
		"set two result=met proof=again\nset three result=met\nrm four --force\nrename one uno\n", "batch")
	want := `dropped from uno, as its value is new: result met, proof "first"` + "\n" +
		`dropped from three, as its value is new: proof "third"` + "\n"
	if r.code != 0 || !strings.HasSuffix(r.out, "\n"+want) || strings.Count(r.out, "dropped from") != 2 {
		t.Errorf("the batch gives %+v, want it to end with\n%s", r, want)
	}
}

func TestSetGivesWhatItDroppedInJSON(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "eval", "Speed", "--id", "speed", "--class", "threshold", "--target", "5", "--value", "4", "--result", "met", "--proof", "monday")
	want := `{"dropped":[{"id":"speed","result":"met","proof":"monday","why":"value"}]}` + "\n"
	if got := p.pmoOK("set", "speed", "value=3", "--dry-run", "--json", "--select", "dropped"); got != want {
		t.Errorf("a dry run says %s, want %s", got, want)
	}
	if got := p.pmoOK("set", "speed", "value=3", "--json", "--select", "dropped"); got != want {
		t.Errorf("set says %s, want %s", got, want)
	}
	if got := p.pmoOK("set", "speed", "value=2", "--json"); strings.Contains(got, "dropped") {
		t.Errorf("nothing was dropped, and set says %s", got)
	}
}
