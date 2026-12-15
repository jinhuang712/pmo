package engine

import (
	"errors"
	"testing"
)

// A key that no row has is a usage error, in a sort and in a grouping, and the facts a key reads are derived.
func TestKeysOfASortAndAGroupingAreChecked(t *testing.T) {
	var e *Error
	if _, err := keyFacts([]string{"bogus"}, nil); !errors.As(err, &e) || !e.Usage {
		t.Errorf("--sort bogus: %v", err)
	}
	if _, err := keyFacts(nil, []string{"bogus"}); !errors.As(err, &e) || !e.Usage {
		t.Errorf("--by bogus: %v", err)
	}
	names, err := keyFacts([]string{"-owner", "priority"}, []string{"phase"})
	if err != nil || len(names) != 2 || names[0] != "owner" || names[1] != "phase" {
		t.Errorf("facts: %v %v", names, err)
	}
}
