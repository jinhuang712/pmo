package main

import (
	"os"
	"testing"
)

func TestApprovalBoundToReviewedCoverage(t *testing.T) {
	a := assessment{application: approval{Commit: "candidate", Tag: "v1.2.3", Coverage: make(map[string]coverage)}}
	a.requireReview("trial", "first")
	a.requireReview("trial", "second")
	template, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := template.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := a.writeReview(template); err != nil {
		t.Fatal(err)
	}
	data, err := template.ReadFile("review.json")
	if err != nil {
		t.Fatal(err)
	}
	if a.checkApproval(data) == nil {
		t.Fatal("an unfilled review template authorized publication")
	}
	const reviewed = `{"tag":"v1.2.3","commit":"candidate","approved":true,"coverage":{"trial":{"targets":["second","first"],"reviewed":true,"proof":"local trial"}}}`
	if err := a.checkApproval([]byte(reviewed)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "null", reviewed + "{}", reviewed[:len(reviewed)-1] + `,"extra":true}`} {
		if a.checkApproval([]byte(invalid)) == nil {
			t.Fatal("invalid approval accepted")
		}
	}
	a.downstream++
	if a.checkApproval([]byte(reviewed)) == nil {
		t.Fatal("candidate coverage cleared a different unmet condition")
	}
}
