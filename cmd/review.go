package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/bmaltais/tko/internal/capture"
	"github.com/bmaltais/tko/internal/compress"
	"github.com/bmaltais/tko/internal/config"
	"github.com/bmaltais/tko/internal/profile"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var reviewCmd = &cobra.Command{
	Use:   "review <cmd-sig>",
	Short: "Refine an existing compression profile using saved raw+compressed pairs",
	Args:  cobra.ExactArgs(1),
	RunE:  runReview,
}

var reviewDump bool
var reviewModel string
var reviewKey string
var reviewMaxCaptures int

func init() {
	reviewCmd.Flags().BoolVar(&reviewDump, "dump", false, "Print raw+compressed pairs for external (skill) analysis")
	reviewCmd.Flags().StringVar(&reviewModel, "model", "", "Claude model to use (default: from config)")
	reviewCmd.Flags().StringVar(&reviewKey, "key", "", "Anthropic API key (default: ANTHROPIC_API_KEY env var)")
	reviewCmd.Flags().IntVar(&reviewMaxCaptures, "max-captures", 5, "Maximum captures to review")
}

func runReview(_ *cobra.Command, args []string) error {
	sig := args[0]
	cfg := config.Load()

	p, err := profile.Load(sig)
	if err != nil {
		return fmt.Errorf("cannot load profile for %q: %w", sig, err)
	}
	if p == nil {
		return fmt.Errorf("no profile found for %q\nRun: tko analyze %s first", sig, sig)
	}

	files, err := capture.List(sig)
	if err != nil {
		return fmt.Errorf("cannot list captures for %q: %w", sig, err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no captures found for %q — need captured runs to review", sig)
	}

	files = mostRecent(files, reviewMaxCaptures)

	// Build raw+compressed pairs.
	type pair struct {
		raw        string
		compressed string
	}
	var pairs []pair
	for _, f := range files {
		raw, err := capture.LoadRaw(f.Path)
		if err != nil {
			continue
		}
		result, err := compress.Apply(p, raw, 0)
		if err != nil {
			continue
		}
		pairs = append(pairs, pair{raw: raw, compressed: result.Output})
	}

	if len(pairs) == 0 {
		return fmt.Errorf("could not build any raw/compressed pairs")
	}

	// --dump mode: print pairs for Claude Code skill to process.
	if reviewDump {
		for i, pr := range pairs {
			fmt.Printf("=== PAIR %d RAW ===\n%s\n", i+1, truncate(pr.raw, 2000))
			fmt.Printf("=== PAIR %d COMPRESSED ===\n%s\n", i+1, truncate(pr.compressed, 1000))
		}
		fmt.Println("\n=== CURRENT PROFILE ===")
		profileJSON, _ := profileToJSON(p)
		fmt.Println(profileJSON)
		return nil
	}

	// API mode.
	apiKey := reviewKey
	if apiKey == "" {
		apiKey = cfg.AnthropicAPIKey
	}
	if apiKey == "" {
		return fmt.Errorf(
			"no API key found — use --dump for Claude Code skill mode:\n  tko review %s --dump", sig)
	}

	model := reviewModel
	if model == "" {
		model = cfg.AnalysisModel
	}

	color.New(color.FgCyan).Printf("[tko] reviewing %d pairs for %q using %s...\n", len(pairs), sig, model)

	// Build review prompt.
	profileJSON, err := profileToJSON(p)
	if err != nil {
		return err
	}

	var pairText strings.Builder
	for i, pr := range pairs {
		pairText.WriteString(fmt.Sprintf("\n--- Pair %d ---\nRAW:\n%s\n\nCOMPRESSED:\n%s\n",
			i+1, truncate(pr.raw, 2000), truncate(pr.compressed, 1000)))
	}

	prompt := fmt.Sprintf(`You are a token compression expert reviewing an existing compression profile.

CURRENT PROFILE JSON:
%s

RAW vs COMPRESSED PAIRS (what is currently being stripped):
%s

Review whether the compression is:
1. Too aggressive (dropping important error context, useful output)
2. Not aggressive enough (leaving noise that could be stripped)

Return ONLY an updated JSON profile (same schema, same structure). Bump "version" by 1, update "updated_at" to now, increment "analysis_runs". If the profile is already optimal, return it unchanged with bumped version.

Return ONLY valid JSON, no explanation, no markdown.`,
		profileJSON, pairText.String())

	responseText, err := callClaudeAPI(apiKey, model, prompt)
	if err != nil {
		return fmt.Errorf("LLM review failed: %w", err)
	}

	updated, err := parseProfileFromResponse(p.Command, p.Subcommand, responseText)
	if err != nil {
		return err
	}
	updated.AnalysisRuns = p.AnalysisRuns + 1
	updated.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if err := profile.Save(updated); err != nil {
		return fmt.Errorf("cannot save updated profile: %w", err)
	}

	color.New(color.FgGreen).Printf("[tko] profile updated for %q (v%d → v%d, %d strategies)\n",
		sig, p.Version, updated.Version, len(updated.Strategies))
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n[truncated]"
}

func profileToJSON(p *profile.Profile) (string, error) {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
