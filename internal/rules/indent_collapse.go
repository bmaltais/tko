package rules

import (
	"fmt"
	"strings"
)

// IndentCollapse collapses deeply indented blocks into summary lines.
// Lines indented beyond MaxDepth levels (2-space or tab) are grouped under their parent.
type IndentCollapse struct {
	MaxDepth int
}

func indentLevel(line string) int {
	level := 0
	for _, ch := range line {
		if ch == '\t' {
			level++
		} else if ch == ' ' {
			level++
		} else {
			break
		}
	}
	// Normalize: count 2-space runs as one level.
	return level / 2
}

func (r *IndentCollapse) Apply(lines []string, _ int) []string {
	var out []string
	skipUntilLevel := -1
	hiddenCount := 0
	lastParent := ""

	flush := func() {
		if hiddenCount > 0 {
			out = append(out, fmt.Sprintf("%s  [... %d lines collapsed ...]", lastParent, hiddenCount))
			hiddenCount = 0
		}
	}

	for _, l := range lines {
		lvl := indentLevel(l)
		if skipUntilLevel >= 0 {
			if lvl > skipUntilLevel {
				hiddenCount++
				continue
			}
			flush()
			skipUntilLevel = -1
		}
		if lvl >= r.MaxDepth {
			lastParent = strings.Repeat("  ", r.MaxDepth-1)
			skipUntilLevel = r.MaxDepth - 1
			hiddenCount = 1
			continue
		}
		out = append(out, l)
	}
	flush()
	return out
}
