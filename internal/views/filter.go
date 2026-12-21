package views

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The words a filter of a key takes besides a value: that the key has no value, or has one.
const (
	FactNone = ":none"
	FactAny  = ":any"
)

// errAge says what a duration of a filter of a time is.
var errAge = errors.New("a positive duration such as 7d or 48h")

// ParseAge reads a positive duration, as a number of days such as 7d or as Go writes one, such as 48h.
func ParseAge(raw string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(raw, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n < 1 {
			return 0, errAge
		}
		return time.Duration(n) * hoursPerDay * time.Hour, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, errAge
	}
	return d, nil
}

// KeyFilter keeps the rows whose key has one of the values wanted: a word of an enum, a count, or an ID or a word
// that a list holds; for a time, a duration, which keeps a time within that long before now. FactNone keeps a row
// with no value, a count of 0 or a time since the first commit, and FactAny one with a value, a count above 0 or a
// time recorded later. FactNone also keeps a row that a derived fact does not apply to. Several wants keep a row that
// meets any of them.
type KeyFilter struct {
	Name string
	Want []string
}

// Keeps reports whether a row passes the filter at the moment now.
func (kf KeyFilter) Keeps(r index.Row, now time.Time) bool {
	k, _ := RowKeyOf(kf.Name)
	vals := k.Values(r)
	empty := len(vals) == 0 || (k.typ == keyCount && vals[0] == "0") || (k.typ == keyTime && vals[0] == SinceFirstCommit)
	return slices.ContainsFunc(kf.Want, func(w string) bool {
		switch w {
		case FactNone:
			return empty
		case FactAny:
			return !empty
		}
		return k.matches(w, vals, now)
	})
}

// matches reports whether values of the key meet one value wanted. A time since the first commit is in no window
// before now, since bringing an item in is no change of it.
func (k RowKey) matches(w string, vals []string, now time.Time) bool {
	if k.typ == keyCount {
		n, err := strconv.Atoi(w)
		return err == nil && slices.Contains(vals, strconv.Itoa(n))
	}
	if k.typ != keyTime {
		return slices.Contains(vals, w)
	}
	d, err := ParseAge(w)
	if err != nil || len(vals) == 0 || vals[0] == SinceFirstCommit {
		return false
	}
	at, _ := strconv.ParseInt(vals[0], 10, 64)
	return at >= now.Add(-d).Unix()
}

// Fits says whether a filter of the key can take a value: an enum takes its words alone, and every other key also
// FactNone and FactAny, which are all that a text or a measure takes, since a search of text is find's.
func (k RowKey) Fits(p *preset.Preset, w string) bool {
	switch {
	case w == FactNone || w == FactAny:
		return k.typ != keyEnum
	case k.typ == keyEnum:
		return slices.Contains(k.order(p), w)
	case k.typ == keyCount:
		n, err := strconv.Atoi(w)
		return err == nil && n >= 0
	case k.typ == keyTime:
		_, err := ParseAge(w)
		return err == nil
	case k.IDs || k.list:
		return w != ""
	}
	return false
}

// Takes says what a filter of the key takes.
func (k RowKey) Takes(p *preset.Preset) string {
	both := ", " + FactNone + " for none or " + FactAny + " for any"
	switch {
	case k.typ == keyEnum:
		return "one of " + strings.Join(k.order(p), ", ")
	case k.typ == keyCount && k.none != "":
		return "a count, " + FactNone + " for " + k.none + ", or " + FactAny + " for any count"
	case k.typ == keyCount:
		return "a count, " + FactNone + " for 0 or " + FactAny + " for more than 0"
	case k.typ == keyTime:
		return errAge.Error() + ", " + FactNone + " for none or since the first commit, or " + FactAny + " for a time recorded after it"
	case k.IDs:
		return "an ID" + both
	case k.list:
		return "a word" + both
	}
	return FactNone + " or " + FactAny
}
