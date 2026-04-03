package rules

import (
	"fmt"
	"regexp"
)

// ExtractSummary keeps lines that match any of the given patterns, discarding all others.
// Useful for pulling out summary/result lines from verbose output.
type ExtractSummary struct {
	patterns []*regexp.Regexp
}

func newExtractSummary(patterns []string) (*ExtractSummary, error) {
	var compiled []*regexp.Regexp
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("extract_summary: invalid pattern %q: %w", p, err)
		}
		compiled = append(compiled, re)
	}
	return &ExtractSummary{patterns: compiled}, nil
}

func (r *ExtractSummary) Apply(lines []string, _ int) []string {
	var out []string
	for _, l := range lines {
		for _, re := range r.patterns {
			if re.MatchString(l) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}
