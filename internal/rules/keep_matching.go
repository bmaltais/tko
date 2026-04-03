package rules

import (
	"fmt"
	"regexp"
)

// KeepMatching retains only lines that match the regex.
// If OnExitNonzeroOnly is true, the rule is a no-op when exit code is 0.
type KeepMatching struct {
	re                *regexp.Regexp
	onExitNonzeroOnly bool
}

func newKeepMatching(pattern string, onExitNonzeroOnly bool) (*KeepMatching, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("keep_matching: invalid pattern %q: %w", pattern, err)
	}
	return &KeepMatching{re: re, onExitNonzeroOnly: onExitNonzeroOnly}, nil
}

func (r *KeepMatching) Apply(lines []string, exitCode int) []string {
	if r.onExitNonzeroOnly && exitCode == 0 {
		return lines
	}
	out := lines[:0]
	for _, l := range lines {
		if r.re.MatchString(l) {
			out = append(out, l)
		}
	}
	return out
}
