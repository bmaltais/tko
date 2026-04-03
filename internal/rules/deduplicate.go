package rules

import (
	"fmt"
	"regexp"
)

// Deduplicate collapses repeated lines matching a regex.
// Up to MaxOccurrences lines are kept; extras are replaced with a count summary.
type Deduplicate struct {
	re             *regexp.Regexp
	maxOccurrences int
	showCount      bool
}

func newDeduplicate(pattern string, maxOccurrences int, showCount bool) (*Deduplicate, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("deduplicate: invalid pattern %q: %w", pattern, err)
	}
	if maxOccurrences <= 0 {
		maxOccurrences = 1
	}
	return &Deduplicate{re: re, maxOccurrences: maxOccurrences, showCount: showCount}, nil
}

func (r *Deduplicate) Apply(lines []string, _ int) []string {
	count := 0
	var out []string
	for _, l := range lines {
		if r.re.MatchString(l) {
			count++
			if count <= r.maxOccurrences {
				out = append(out, l)
			}
		} else {
			out = append(out, l)
		}
	}
	if r.showCount && count > r.maxOccurrences {
		out = append(out, fmt.Sprintf("[... %d more matching lines omitted]", count-r.maxOccurrences))
	}
	return out
}
