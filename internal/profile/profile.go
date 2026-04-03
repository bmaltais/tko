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
