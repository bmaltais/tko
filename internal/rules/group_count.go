package rules

import (
	"fmt"
	"regexp"
)

// GroupAndCount matches lines by regex, counts them, and replaces all matches
// with a single summary line: "<label>: N occurrences".
type GroupAndCount struct {
	re    *regexp.Regexp
	label string
}

func newGroupAndCount(pattern, label string) (*GroupAndCount, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("group_and_count: invalid pattern %q: %w", pattern, err)
	}
	if label == "" {
		label = "match"
	}
	return &GroupAndCount{re: re, label: label}, nil
}

func (r *GroupAndCount) Apply(lines []string, _ int) []string {
	count := 0
	var nonMatching []string
	for _, l := range lines {
		if r.re.MatchString(l) {
			count++
		} else {
			nonMatching = append(nonMatching, l)
		}
	}
	if count > 0 {
		nonMatching = append(nonMatching, fmt.Sprintf("%s: %d occurrence(s)", r.label, count))
	}
	return nonMatching
}
