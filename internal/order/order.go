// Package order sorts lists of many types with one sort.
package order

import "sort"

// By sorts s as slices.SortFunc does. The library makes its sort again for every type of element, about 13 KB of the
// program each, and the archive of a release has a limit. By shares one copy, which moves elements more slowly: it is
// for a short list or a rare sort, and a list that every command sorts keeps slices.SortFunc.
func By[T any](s []T, compare func(a, b T) int) {
	sort.Slice(s, func(i, j int) bool { return compare(s[i], s[j]) < 0 })
}
