package store

import (
	"crypto/rand"
	"math/big"
	"strings"
)

// IDAlphabet leaves out i, l, o and u.
const IDAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// IDLetters is the part of the alphabet an ID may start with.
const IDLetters = "abcdefghjkmnpqrstvwxyz"

// IDLen is the length of an ID.
const IDLen = 5

// ValidID reports whether s is a well-formed ID.
func ValidID(s string) bool {
	if len(s) != IDLen {
		return false
	}
	for i := range len(s) {
		alpha := IDAlphabet
		if i == 0 {
			alpha = IDLetters
		}
		if !containsByte(alpha, s[i]) {
			return false
		}
	}
	return true
}

func containsByte(s string, b byte) bool { return strings.IndexByte(s, b) >= 0 }

func randIndex(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err) // the system source of randomness failed
	}
	return int(v.Int64())
}

// RandomID draws one ID at random.
func RandomID() string {
	b := make([]byte, IDLen)
	b[0] = IDLetters[randIndex(len(IDLetters))]
	for i := range IDLen - 1 {
		b[i+1] = IDAlphabet[randIndex(len(IDAlphabet))]
	}
	return string(b)
}

func newID(taken func(string) bool) string {
	for {
		id := RandomID()
		if !taken(id) {
			return id
		}
	}
}
