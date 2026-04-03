package rules

import "fmt"

// HeadTail keeps the first Head lines and last Tail lines,
// inserting a marker for omitted lines in between.
type HeadTail struct {
	Head int
	Tail int
}

func (r *HeadTail) Apply(lines []string, _ int) []string {
	h := r.Head
	t := r.Tail
	total := len(lines)

	if h <= 0 && t <= 0 {
		return lines
	}
	if h <= 0 {
		h = 0
	}
	if t <= 0 {
		t = 0
	}
	if h+t >= total {
		return lines
	}

	omitted := total - h - t
	var out []string
	out = append(out, lines[:h]...)
	out = append(out, fmt.Sprintf("[... %d lines omitted ...]", omitted))
	out = append(out, lines[total-t:]...)
	return out
}
