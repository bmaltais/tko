// Package compress applies a profile's rule pipeline to raw command output.
package compress

import (
	"strings"

	"github.com/bmaltais/tko/internal/profile"
	"github.com/bmaltais/tko/internal/rules"
)

// Result holds the compressed output and token savings metadata.
type Result struct {
	Output           string
	RawBytes         int
	CompressedBytes  int
	RawTokens        int
	CompressedTokens int
}

// SavedTokens returns the number of tokens eliminated by compression.
func (r *Result) SavedTokens() int {
	return r.RawTokens - r.CompressedTokens
}

// Apply runs the profile's strategies against rawOutput.
func Apply(p *profile.Profile, rawOutput string, exitCode int) (*Result, error) {
	ruleSet, err := rules.Build(p.Strategies)
	if err != nil {
		return nil, err
	}

	lines := splitLines(rawOutput)
	lines = rules.Apply(ruleSet, lines, exitCode)
	compressed := strings.Join(lines, "\n")

	rawBytes := len(rawOutput)
	compBytes := len(compressed)

	return &Result{
		Output:           compressed,
		RawBytes:         rawBytes,
		CompressedBytes:  compBytes,
		RawTokens:        bytesToTokens(rawBytes),
		CompressedTokens: bytesToTokens(compBytes),
	}, nil
}

// PassThrough returns a Result with no compression applied.
func PassThrough(rawOutput string) *Result {
	b := len(rawOutput)
	t := bytesToTokens(b)
	return &Result{
		Output:           rawOutput,
		RawBytes:         b,
		CompressedBytes:  b,
		RawTokens:        t,
		CompressedTokens: t,
	}
}

func splitLines(s string) []string {
	// Preserve platform line endings by splitting on \n after stripping \r.
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// bytesToTokens estimates token count using the ~4 chars/token heuristic.
func bytesToTokens(n int) int {
	if n <= 0 {
		return 0
	}
	return (n + 3) / 4
}
