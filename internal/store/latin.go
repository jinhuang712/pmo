package store

import "unicode"

// latin lists the letters that stand for each plain one in an ID, so that "Café menu" becomes cafe-menu.
var latin = map[string]string{
	"a": "àáâãäåāăą", "ae": "æ", "c": "çćĉċč", "d": "ďđð", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ", "i": "ìíîïĩīĭįı",
	"j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏő", "oe": "œ", "r": "ŕŗř", "s": "śŝşšș", "ss": "ß",
	"t": "ţťŧț", "th": "þ", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
}

var plainOf = plainLetters()

func plainLetters() map[rune]string {
	out := map[rune]string{}
	for plain, letters := range latin {
		for _, r := range letters {
			out[r] = plain
		}
	}
	return out
}

// plainLetter gives what a lowercase character is in an ID, and false for one that parts two words.
// An accent that is a character of its own is nothing, and parts nothing.
func plainLetter(r rune) (string, bool) {
	if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
		return string(r), true
	}
	if unicode.Is(unicode.Mn, r) {
		return "", true
	}
	s, ok := plainOf[r]
	if ok {
		return s, true
	}
	if isIDLetter(r) {
		return string(r), true
	}
	return "", false
}
