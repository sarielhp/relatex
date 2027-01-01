package papersource

import "strings"

// authorsDeclared reports whether some reason declares that no author name is typed.
// It is true only when a reason has the prefix "authors:" and contains either
// "no name is typed" or "authors role printed no name".
func authorsDeclared(unobserved []string) bool {
	for _, reason := range unobserved {
		if strings.HasPrefix(reason, "authors:") &&
			(strings.Contains(reason, "no name is typed") || strings.Contains(reason, "authors role printed no name")) {
			return true
		}
	}
	return false
}
