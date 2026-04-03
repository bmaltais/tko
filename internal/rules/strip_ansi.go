package rules

import "regexp"

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\x1b[()][AB012]|\x1b=|\r`)

// StripANSI removes ANSI escape sequences and carriage returns.
type StripANSI struct{}

func (r *StripANSI) Apply(lines []string, _ int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansiEscape.ReplaceAllString(l, "")
	}
	return out
}
