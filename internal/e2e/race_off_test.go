//go:build !race

package e2e

// raceBuild is true when the tests run with -race: the program that they start is then built with -race too.
const raceBuild = false
