//go:build race

package e2e

// raceBuild is true when the tests run with -race: the program that they start is then built with -race too, since the
// races that matter, such as two commands at once on one store, are in the program and not in the test.
const raceBuild = true
