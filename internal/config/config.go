// Package config loads and provides tko's global configuration from config.toml.
package config

import (
	"encoding/json"
	"os"

	"github.com/bmaltais/tko/internal/xdg"
)

// Config holds global tko settings.
type Config struct {
	// Level is the default compression aggressiveness: "none", "minimal", "normal", "aggressive".
	Level string `json:"level"`

	// ExcludedCommands lists command signatures that tko passes through unchanged.
	ExcludedCommands []string `json:"excluded_commands"`

	// CaptureRetention is the default number of raw captures to keep per command sig.
	CaptureRetention int `json:"capture_retention"`

	// TeeOnFailure saves full raw output when a command exits non-zero.
	TeeOnFailure bool `json:"tee_on_failure"`

	// AnthropicAPIKey overrides the ANTHROPIC_API_KEY env var.
	AnthropicAPIKey string `json:"anthropic_api_key,omitempty"`

	// AnalysisModel is the Claude model used for profile generation.
	AnalysisModel string `json:"analysis_model"`
}

var defaults = Config{
	Level:            "normal",
	CaptureRetention: 10,
	TeeOnFailure:     true,
	AnalysisModel:    "claude-sonnet-4-6",
}

// Load reads config.toml. Missing file returns defaults without error.
func Load() Config {
	path := xdg.ConfigFile()
	data, err := os.ReadFile(path)
	if err != nil {
		return defaults
	}
	cfg := defaults
	// Simple JSON fallback — we store as JSON for now (TOML adds a dep).
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaults
	}
	return cfg
}

// Save writes cfg to config.toml.
func Save(cfg Config) error {
	if err := os.MkdirAll(xdg.ConfigDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(xdg.ConfigFile(), data, 0o644)
}

// IsExcluded returns true if the command signature is in the exclusion list.
func (c Config) IsExcluded(sig string) bool {
	for _, ex := range c.ExcludedCommands {
		if ex == sig {
			return true
		}
	}
	return false
}
