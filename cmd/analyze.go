package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/bmaltais/tko/internal/capture"
	"github.com/bmaltais/tko/internal/config"
	"github.com/bmaltais/tko/internal/profile"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var analyzeCmd = &cobra.Command{
	Use:   "analyze <cmd-sig>",
	Short: "Generate a compression profile for a command (uses LLM or --dump for skill mode)",
	Args:  cobra.ExactArgs(1),
	RunE:  runAnalyze,
}

var analyzeDump bool
var analyzeModel string
var analyzeKey string
var analyzeMaxCaptures int

func init() {
	analyzeCmd.Flags().BoolVar(&analyzeDump, "dump", false, "Print capture file paths for external (skill) analysis instead of calling LLM")
	analyzeCmd.Flags().StringVar(&analyzeModel, "model", "", "Claude model to use (default: from config)")
	analyzeCmd.Flags().StringVar(&analyzeKey, "key", "", "Anthropic API key (default: ANTHROPIC_API_KEY env var)")
	analyzeCmd.Flags().IntVar(&analyzeMaxCaptures, "max-captures", 5, "Maximum captures to include in analysis")
}

func runAnalyze(_ *cobra.Command, args []string) error {
	sig := args[0]
	cfg := config.Load()

	files, err := capture.List(sig)
	if err != nil {
		return fmt.Errorf("cannot list captures for %q: %w", sig, err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no captures found for %q\nRun: tko %s ... first to collect samples", sig, strings.ReplaceAll(sig, "-", " "))
	}

	// --dump mode: print capture paths for the Claude Code skill to process.
	if analyzeDump {
		// Print the most recent N captures.
		files = mostRecent(files, analyzeMaxCaptures)
		for _, f := range files {
			fmt.Println(f.Path)
		}
		return nil
	}

	// API mode: call Claude to generate the profile.
	apiKey := analyzeKey
	if apiKey == "" {
		apiKey = os.Getenv("ANTHROPIC_API_KEY")
	}
	if apiKey == "" {
		apiKey = cfg.AnthropicAPIKey
	}
	if apiKey == "" {
		return fmt.Errorf(
			"no API key found\n" +
				"Set ANTHROPIC_API_KEY env var, or use --dump for Claude Code skill mode:\n" +
				"  tko analyze %s --dump", sig)
	}

	model := analyzeModel
	if model == "" {
		model = cfg.AnalysisModel
	}

	color.New(color.FgCyan).Printf("[tko] analyzing %d captures for %q using %s...\n", min(len(files), analyzeMaxCaptures), sig, model)

	p, err := generateProfile(sig, files, apiKey, model)
	if err != nil {
		return fmt.Errorf("LLM analysis failed: %w", err)
	}

	if err := profile.Save(p); err != nil {
		return fmt.Errorf("cannot save profile: %w", err)
	}

	color.New(color.FgGreen).Printf("[tko] profile saved for %q (%d strategies)\n", sig, len(p.Strategies))
	return nil
}

// generateProfile calls the Claude API with sample captures and parses the returned profile.
func generateProfile(sig string, files []capture.CaptureFile, apiKey, model string) (*profile.Profile, error) {
	files = mostRecent(files, analyzeMaxCaptures)

	var samples []string
	for _, f := range files {
		raw, err := capture.LoadRaw(f.Path)
		if err != nil {
			continue
		}
		// Truncate each sample to 2000 chars.
		if len(raw) > 2000 {
			raw = raw[:2000] + "\n[truncated]"
		}
		samples = append(samples, raw)
	}

	command, subcommand := profile.ParseSig(sig)

	prompt := buildAnalysisPrompt(command, subcommand, samples)
	responseText, err := callClaudeAPI(apiKey, model, prompt)
	if err != nil {
		return nil, err
	}

	return parseProfileFromResponse(command, subcommand, responseText)
}

func buildAnalysisPrompt(command, subcommand string, samples []string) string {
	sig := profile.Sig(command, subcommand)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`You are a token compression expert. Analyze the following raw CLI output samples from the command "%s" and generate a JSON compression profile.

The profile should dramatically reduce token count (target 70-95%%) while preserving:
- Error messages and failure details
- Summary lines (counts, totals, results)
- Any line that would change how an AI assistant responds

Return ONLY valid JSON matching this exact schema (no markdown, no explanation):

{
  "command": "%s",
  "subcommand": "%s",
  "version": 1,
  "created_at": "%s",
  "updated_at": "%s",
  "analysis_runs": 1,
  "tee_on_failure": true,
  "capture_retention": 10,
  "strategies": [
    { "type": "strip_ansi" },
    { "type": "strip_blank_lines" },
    ... additional strategies ...
  ]
}

Available strategy types:
- strip_ansi: remove ANSI escape codes
- strip_blank_lines: remove empty lines
- strip_matching: {"type":"strip_matching","pattern":"<regex>","reason":"<why safe to strip>"}
- keep_matching: {"type":"keep_matching","pattern":"<regex>","on_exit_nonzero_only":true}
- deduplicate: {"type":"deduplicate","pattern":"<regex>","max_occurrences":3,"show_count":true}
- extract_summary: {"type":"extract_summary","patterns":["<regex1>","<regex2>"]}
- group_and_count: {"type":"group_and_count","pattern":"<regex>","label":"<label>"}
- head_tail: {"type":"head_tail","head":5,"tail":20}
- json_keys_only: {"type":"json_keys_only","depth":1}
- indent_collapse: {"type":"indent_collapse","max_depth":2}

IMPORTANT: Always start with strip_ansi and strip_blank_lines. For strip_matching, only strip lines that are ALWAYS noise (progress bars, "ok" lines for passing tests, redundant timestamps). Never strip error context.

Sample outputs to analyze:
`, sig, command, subcommand, time.Now().UTC().Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339)))

	for i, sample := range samples {
		sb.WriteString(fmt.Sprintf("\n--- Sample %d ---\n%s\n", i+1, sample))
	}

	return sb.String()
}

func callClaudeAPI(apiKey, model, prompt string) (string, error) {
	reqBody, _ := json.Marshal(map[string]interface{}{
		"model":      model,
		"max_tokens": 2048,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	})

	req, err := http.NewRequest("POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("API request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var apiResp struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return "", fmt.Errorf("cannot parse API response: %w", err)
	}
	if len(apiResp.Content) == 0 {
		return "", fmt.Errorf("empty API response")
	}
	return apiResp.Content[0].Text, nil
}

func parseProfileFromResponse(command, subcommand, text string) (*profile.Profile, error) {
	// Extract JSON from response (may have surrounding text).
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start == -1 || end == -1 || end <= start {
		return nil, fmt.Errorf("no JSON object found in LLM response")
	}
	jsonStr := text[start : end+1]

	var p profile.Profile
	if err := json.Unmarshal([]byte(jsonStr), &p); err != nil {
		return nil, fmt.Errorf("invalid profile JSON from LLM: %w\nResponse: %s", err, jsonStr)
	}

	// Ensure required fields.
	if p.Command == "" {
		p.Command = command
	}
	if p.Subcommand == "" {
		p.Subcommand = subcommand
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if p.CreatedAt == "" {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	if p.CaptureRetention == 0 {
		p.CaptureRetention = 10
	}

	return &p, nil
}

func mostRecent(files []capture.CaptureFile, n int) []capture.CaptureFile {
	if len(files) <= n {
		return files
	}
	return files[len(files)-n:]
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
