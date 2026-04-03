package rules

import "strings"

// StripBlankLines removes lines that are empty or contain only whitespace.
type StripBlankLines struct{}

func (r *StripBlankLines) Apply(lines []string, _ int) []string {
	out := lines[:0]
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}
