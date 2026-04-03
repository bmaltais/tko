// Package rules implements the compression rule engine.
// Each rule type implements the Rule interface and is registered by name.
package rules

import (
	"fmt"

	"github.com/bmaltais/tko/internal/profile"
)

// Rule applies a single compression strategy to a slice of lines.
type Rule interface {
	Apply(lines []string, exitCode int) []string
}

// Build constructs the ordered list of Rule objects from a profile's strategies.
func Build(strategies []profile.Strategy) ([]Rule, error) {
	var rules []Rule
	for _, s := range strategies {
		r, err := buildOne(s)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// Apply runs all rules sequentially against lines.
func Apply(rules []Rule, lines []string, exitCode int) []string {
	for _, r := range rules {
		lines = r.Apply(lines, exitCode)
	}
	return lines
}

func buildOne(s profile.Strategy) (Rule, error) {
	switch s.Type {
	case "strip_ansi":
		return &StripANSI{}, nil
	case "strip_blank_lines":
		return &StripBlankLines{}, nil
	case "strip_matching":
		return newStripMatching(s.Pattern)
	case "keep_matching":
		return newKeepMatching(s.Pattern, s.OnExitNonzeroOnly)
	case "deduplicate":
		return newDeduplicate(s.Pattern, s.MaxOccurrences, s.ShowCount)
	case "extract_summary":
		return newExtractSummary(s.Patterns)
	case "group_and_count":
		return newGroupAndCount(s.Pattern, s.Label)
	case "head_tail":
		return &HeadTail{Head: s.Head, Tail: s.Tail}, nil
	case "json_keys_only":
		d := s.Depth
		if d <= 0 {
			d = 1
		}
		return &JSONKeysOnly{Depth: d}, nil
	case "indent_collapse":
		d := s.MaxDepth
		if d <= 0 {
			d = 2
		}
		return &IndentCollapse{MaxDepth: d}, nil
	default:
		return nil, fmt.Errorf("unknown rule type: %q", s.Type)
	}
}
