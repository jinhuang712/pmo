package store

import "testing"

func TestStepIsOnTheItemInVersion1AndOnTheLinkInVersion2(t *testing.T) {
	one := mustParse(t, "pmo 1\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it\n\n== cp-b\nkind: checkpoint\n\nlink: delivers it\n\n== it\nkind: feature\n\nstep: a5\n")
	l := Link{"delivers", "it"}
	if one.Step(one.Items["cp-a"], l, one.Items["it"]) != "a5" || one.Step(one.Items["cp-b"], l, one.Items["it"]) != "a5" {
		t.Fatal("version 1 reads the item's step for each checkpoint")
	}
	one.SetStep(one.Items["cp-a"], l, one.Items["it"], "b")
	if one.Items["it"].Step != "b" || one.Step(one.Items["cp-b"], l, one.Items["it"]) != "b" {
		t.Fatal("version 1 sets the item's step, which both checkpoints share")
	}
	two := mustParse(t, "pmo 2\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it step=a5\n\n== cp-b\nkind: checkpoint\n\nlink: delivers it step=c\n\n== it\nkind: feature\n")
	two.SetStep(two.Items["cp-a"], l, two.Items["it"], "b")
	if two.Step(two.Items["cp-a"], l, two.Items["it"]) != "b" || two.Step(two.Items["cp-b"], l, two.Items["it"]) != "c" {
		t.Fatal("version 2 keeps a place on each link")
	}
}

func TestUpgradeMovesTheStepToEveryLinkThatDeliversTheItem(t *testing.T) {
	in := "pmo 1\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it\n\nlink: relates it\n\n" +
		"== cp-b\nkind: checkpoint\n\nlink: delivers old-name\n\n" +
		"== it\nkind: feature\n\nrank: a1\n\nstep: a5\n\nwas: old-name\n\n== other\nkind: feature\n\nstep: zz\n"
	m := mustParse(t, in)
	if !m.Upgrade() {
		t.Fatal("a store of version 1 is upgraded")
	}
	want := "pmo 2\n\n== cp-a\nkind: checkpoint\n\nlink: delivers it step=a5\n\nlink: relates it\n\n" +
		"== cp-b\nkind: checkpoint\n\nlink: delivers old-name step=a5\n\n" +
		"== it\nkind: feature\n\nrank: a1\n\nwas: old-name\n\n== other\nkind: feature\n"
	if got := string(m.Bytes()); got != want {
		t.Fatalf("upgraded:\n%s\nwant:\n%s", got, want)
	}
	if m.Upgrade() {
		t.Fatal("a store of version 2 is not upgraded again")
	}
	if _, err := Parse(m.Bytes()); err != nil {
		t.Fatal(err)
	}
}
