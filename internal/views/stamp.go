package views

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// StampWithin is how many bytes at the start of a page hold its stamp.
const StampWithin = 1024

// stampBytes is how much of the hash a stamp keeps.
const stampBytes = 12

// pageStamp finds the stamp in a page. The moment at which the page was written follows it.
var pageStamp = regexp.MustCompile(`<meta name="pmo-page" content="([0-9a-f]+) [0-9]+">`)

// Stamp names what a page shows: the store with these bytes, drawn by this version of the page.
func Stamp(data []byte) (string, error) {
	shell, err := pageShell()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(shell))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil)[:stampBytes]), nil
}

// StampOf reads the stamp at the start of a page, and says whether the file is a page of pmo at all.
func StampOf(head []byte) (string, bool) {
	m := pageStamp.FindSubmatch(head)
	if m == nil {
		return "", false
	}
	return string(m[1]), true
}
