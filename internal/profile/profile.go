// Package profile manages per-command compression profiles stored as JSON.
package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bmaltais/tko/internal/xdg"
)

// Strategy represents one compression rule within a profile.
type Strategy struct {
	Type string `json:"type"`

	// strip_matching / keep_matching / deduplicate / extract_summary / group_and_count
	Pattern  string   `json:"pattern,omitempty"`
	Patterns []string `json:"patterns,omitempty"`
	Reason   string   `json:"reason,omitempty"`

	// keep_matching
	OnExitNonzeroOnly bool `json:"on_exit_nonzero_only,omitempty"`

	// extract_summary
	Keep bool `json:"keep,omitempty"`

	// deduplicate
	MaxOccurrences int  `json:"max_occurrences,omitempty"`
	ShowCount      bool `json:"show_count,omitempty"`

	// group_and_count
	Label string `json:"label,omitempty"`

	// head_tail
	Head int `json:"head,omitempty"`
	Tail int `json:"tail,omitempty"`

	// json_keys_only
	Depth int `json:"depth,omitempty"`

	// indent_collapse
	MaxDepth int `json:"max_depth,omitempty"`
}

// Profile is the full compression profile for a command signature.
type Profile struct {
	Command     string `json:"command"`
	Subcommand  string `json:"subcommand,omitempty"`
	Version     int    `json:"version"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	AnalysisRuns int   `json:"analysis_runs"`

	TeeOnFailure     bool `json:"tee_on_failure"`
	CaptureRetention int  `json:"capture_retention"`

	Strategies []Strategy `json:"strategies"`
}

// Sig returns the command signature string, e.g. "cargo-test".
func Sig(command, subcommand string) string {
	if subcommand == "" {
		return command
	}
	return command + "-" + subcommand
}

// SigFromArgs derives the most specific signature possible from the full
// argument list, adding a qualifier 3rd component when the command+subcommand
// alone would be too coarse.
//
// Examples:
//
//	["uv", "run", "python", "scripts/query.py"]   → "uv-run-query.py"
//	["uv", "run", "-m", "pytest"]                 → "uv-run-pytest"
//	["uv", "run", "--project", "foo", "python", "scripts/eval.py"] → "uv-run-eval.py"
//	["npx", "eslint", "--fix"]                    → "npx-eslint"
//	["node", "scripts/build.js"]                  → "node-build.js"
//	["cargo", "test", "--release"]                → "cargo-test"   (no qualifier needed)
func SigFromArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	command := args[0]
	subcommand := ""
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		subcommand = args[1]
	}
	base := Sig(command, subcommand)

	qualifier := extractQualifier(command, subcommand, args[2:])
	if qualifier == "" {
		return base
	}
	return base + "-" + qualifier
}

// extractQualifier returns an optional 3rd sig component for commands whose
// subcommand alone is not specific enough.
func extractQualifier(command, subcommand string, rest []string) string {
	// interpreters whose name should be skipped when looking for a script
	interpreters := map[string]bool{
		"python": true, "python3": true, "python2": true, "pypy": true, "pypy3": true,
	}

	switch command {
	case "uv":
		if subcommand != "run" {
			return ""
		}
		return scriptQualifier(rest, interpreters)

	case "node", "nodejs":
		// node script.js [args…]
		return scriptQualifier(rest, nil)

	case "npx", "pnpx", "bunx":
		// npx <package> [args…] — use the package name as qualifier
		for _, a := range rest {
			if !strings.HasPrefix(a, "-") {
				return filepath.Base(a)
			}
		}

	case "deno":
		if subcommand == "run" {
			return scriptQualifier(rest, nil)
		}
	}

	return ""
}

// scriptQualifier walks args, skipping flags and optional interpreter names,
// and returns the basename of the first script file it finds.
// If a -m <module> pattern is found, the module name is returned instead.
func scriptQualifier(args []string, skipNames map[string]bool) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-m" || a == "--module" {
			// Next non-empty arg is the module name.
			if i+1 < len(args) {
				return filepath.Base(args[i+1])
			}
			return ""
		}
		if strings.HasPrefix(a, "-") {
			// Flag: skip its value too if it looks like a key=value or bare flag.
			// Simple heuristic: if next arg doesn't start with -, it's the value.
			if !strings.Contains(a, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++ // skip value
			}
			continue
		}
		// Non-flag arg.
		if skipNames != nil && skipNames[a] {
			continue // skip interpreter name
		}
		// Looks like a script path or module.
		return filepath.Base(a)
	}
	return ""
}

// ParseSig splits a sig back into command + subcommand.
func ParseSig(sig string) (command, subcommand string) {
	parts := strings.SplitN(sig, "-", 2)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

// profilePath returns the JSON path for a given sig.
func profilePath(sig string) string {
	return filepath.Join(xdg.ProfilesDir(), sig+".json")
}

// Load loads a profile for the given command sig. Returns nil, nil if not found.
func Load(sig string) (*Profile, error) {
	data, err := os.ReadFile(profilePath(sig))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("invalid profile %s: %w", sig, err)
	}
	return &p, nil
}

// Save persists a profile to disk.
func Save(p *Profile) error {
	if err := os.MkdirAll(xdg.ProfilesDir(), 0o755); err != nil {
		return err
	}
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	sig := Sig(p.Command, p.Subcommand)
	return os.WriteFile(profilePath(sig), data, 0o644)
}

// New creates a new empty profile for the given sig.
func New(command, subcommand string) *Profile {
	now := time.Now().UTC().Format(time.RFC3339)
	return &Profile{
		Command:          command,
		Subcommand:       subcommand,
		Version:          1,
		CreatedAt:        now,
		UpdatedAt:        now,
		AnalysisRuns:     1,
		TeeOnFailure:     true,
		CaptureRetention: 10,
		Strategies:       []Strategy{},
	}
}

// ListAll returns all profile sigs with a profile on disk.
func ListAll() ([]string, error) {
	dir := xdg.ProfilesDir()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sigs []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			sigs = append(sigs, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	return sigs, nil
}
