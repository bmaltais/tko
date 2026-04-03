package rules

import (
	"fmt"
	"regexp"
)

// StripMatching removes lines that match the given regex.
type StripMatching struct {
	re *regexp.Regexp
}

func newStripMatching(pattern string) (*StripMatching, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("strip_matching: invalid pattern %q: %w", pattern, err)
	}
	return &StripMatching{re: re}, nil
}

func (r *StripMatching) Apply(lines []string, _ int) []string {
	out := lines[:0]
	for _, l := range lines {
		if !r.re.MatchString(l) {
			out = append(out, l)
		}
	}
	return out
}
