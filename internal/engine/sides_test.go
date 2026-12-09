package engine_test

import (
	"strings"
	"testing"
)

func TestConflictsOfAMergeNameTheSidesAndGiveThreeValues(t *testing.T) {
	e, dir := diverged(t)
	gitStops(t, dir, "merge", "--no-edit", "other")
	got, err := e.Conflicts()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Unmerged || got.Operation != "merge" || got.Store != "project.pmo" || got.Missing != "" {
		t.Errorf("got %+v", got)
	}
	if len(got.Conflicts) != 1 {
		t.Fatalf("conflicts: %+v", got.Conflicts)
	}
	c := got.Conflicts[0]
	if c.ID != "alpha" || c.Field != "title" || c.Base != "Alpha" || c.Ours != "Alpha on main" || c.Theirs != "Alpha on other" {
		t.Errorf("conflict %+v", c)
	}
	if want := "the branch you are on, main"; got.Ours.Role != want || got.Ours.Subject != "Retitle on main" {
		t.Errorf("ours %+v", got.Ours)
	}
	if want := "the branch you merge in, other"; got.Theirs.Role != want || got.Theirs.Subject != "Retitle on other" || got.Theirs.Word != "theirs" {
		t.Errorf("theirs %+v", got.Theirs)
	}
}

func TestConflictsOfARebaseSayThatOursIsTheBranchRebasedOnto(t *testing.T) {
	e, dir := diverged(t)
	gitIn(t, dir, "checkout", "-q", "other")
	gitStops(t, dir, "rebase", "main")
	got, err := e.Conflicts()
	if err != nil || !got.Unmerged || got.Operation != "rebase" {
		t.Fatalf("got %+v %v", got, err)
	}
	if got.Ours.Branch != "main" || got.Ours.Subject != "Retitle on main" || !strings.HasPrefix(got.Ours.Role, "the branch you rebase onto, main") {
		t.Errorf("ours %+v", got.Ours)
	}
	if got.Theirs.Branch != "other" || got.Theirs.Subject != "Retitle on other" || !strings.HasPrefix(got.Theirs.Role, "your commit that is being replayed") {
		t.Errorf("theirs %+v", got.Theirs)
	}
	if c := got.Conflicts[0]; c.Ours != "Alpha on main" || c.Theirs != "Alpha on other" {
		t.Errorf("conflict %+v", c)
	}
}

func TestConflictsOfACherryPick(t *testing.T) {
	e, dir := diverged(t)
	gitStops(t, dir, "cherry-pick", "other")
	got, err := e.Conflicts()
	if err != nil || got.Operation != "cherry-pick" || got.Theirs.Subject != "Retitle on other" || got.Ours.Branch != "main" {
		t.Errorf("got %+v %v", got, err)
	}
}
