package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/bmaltais/tko/internal/capture"
	"github.com/bmaltais/tko/internal/compress"
	"github.com/bmaltais/tko/internal/config"
	"github.com/bmaltais/tko/internal/profile"
	"github.com/bmaltais/tko/internal/stats"
	"github.com/fatih/color"
	"github.com/spf13/cobra" //nolint:typecheck
)

var rootCmd = &cobra.Command{
	Use:          "tko",
	Short:        "Token Killer — compress CLI output to reduce LLM token consumption",
	SilenceUsage: true,
}

// Execute is the main entrypoint called from main.go for tko subcommands.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// Proxy is the hot-path entrypoint for arbitrary proxied commands.
// Called directly from main.go when the first arg is not a tko subcommand.
func Proxy(args []string) {
	proxyRun(args)
}

func init() {
	rootCmd.AddCommand(analyzeCmd)
	rootCmd.AddCommand(reviewCmd)
	rootCmd.AddCommand(gainCmd)
	rootCmd.AddCommand(initCmd)
}

// proxyRun is the core hot path:
// 1. Parse command + subcommand → sig
// 2. Run real command, capture output
// 3. Apply profile if found, else save capture and pass through
// 4. Log to SQLite
func proxyRun(args []string) {
	cfg := config.Load()

	// Build command signature.
	command := args[0]
	subcommand := ""
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		subcommand = args[1]
	}
	sig := profile.Sig(command, subcommand)

	// Excluded commands pass through without any processing.
	if cfg.IsExcluded(sig) || cfg.IsExcluded(command) {
		if err := passThrough(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// Run the real command.
	rawOutput, exitCode, err := runCommand(args)
	if err != nil {
		// Command failed to start (not found, etc.) — pass through the error.
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitCode)
	}

	// Load profile.
	p, err := profile.Load(sig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tko: profile error: %v\n", err)
	}

	db, dbErr := stats.Open()
	if dbErr != nil {
		// Non-fatal: stats are best-effort.
		db = nil
	}
	if db != nil {
		defer db.Close()
	}

	retention := cfg.CaptureRetention
	teeOnFailure := cfg.TeeOnFailure

	var result *compress.Result

	if p != nil {
		// Hot path: compress using profile.
		if p.CaptureRetention > 0 {
			retention = p.CaptureRetention
		}
		if p.TeeOnFailure {
			teeOnFailure = true
		}

		result, err = compress.Apply(p, rawOutput, exitCode)
		if err != nil {
			// Rule error — fall back to pass-through.
			fmt.Fprintf(os.Stderr, "tko: compress error: %v (passing through)\n", err)
			result = compress.PassThrough(rawOutput)
		}

		fmt.Print(result.Output)

		if db != nil {
			_ = db.Record(stats.Run{
				CommandSig:       sig,
				ExitCode:         exitCode,
				HadProfile:       true,
				RawBytes:         result.RawBytes,
				CompressedBytes:  result.CompressedBytes,
				RawTokens:        result.RawTokens,
				CompressedTokens: result.CompressedTokens,
				ProfileVersion:   p.Version,
			})
		}

		// Print savings hint to stderr so it doesn't pollute stdout.
		if result.RawTokens > 0 && result.SavedTokens() > 0 {
			pct := float64(result.SavedTokens()) / float64(result.RawTokens) * 100
			color.New(color.FgHiBlack).Fprintf(os.Stderr,
				"[tko] %s: %d → %d tokens (−%.0f%%)\n",
				sig, result.RawTokens, result.CompressedTokens, pct)
		}
	} else {
		// Cold path: no profile — save capture, pass through.
		result = compress.PassThrough(rawOutput)
		fmt.Print(result.Output)

		path, saveErr := capture.Save(sig, rawOutput, retention)
		if saveErr != nil {
			fmt.Fprintf(os.Stderr, "tko: capture save error: %v\n", saveErr)
		} else {
			color.New(color.FgYellow).Fprintf(os.Stderr,
				"[tko] no profile for %q — captured to %s\n       run: tko analyze %s\n",
				sig, path, sig)
		}

		if db != nil {
			_ = db.Record(stats.Run{
				CommandSig:       sig,
				ExitCode:         exitCode,
				HadProfile:       false,
				RawBytes:         result.RawBytes,
				CompressedBytes:  result.CompressedBytes,
				RawTokens:        result.RawTokens,
				CompressedTokens: result.CompressedTokens,
			})
		}
	}

	// Tee on failure: save full raw output so LLM can request it.
	if teeOnFailure && exitCode != 0 {
		teePath, teeErr := capture.SaveTee(sig, rawOutput)
		if teeErr == nil {
			color.New(color.FgRed).Fprintf(os.Stderr,
				"[tko] command failed (exit %d) — full output saved to:\n       %s\n",
				exitCode, teePath)
		}
	}

	os.Exit(exitCode)
}

// runCommand executes args[0] with args[1:], capturing combined stdout+stderr.
func runCommand(args []string) (output string, exitCode int, err error) {
	c := exec.Command(args[0], args[1:]...)
	c.Stdin = os.Stdin

	out, execErr := c.CombinedOutput()
	output = string(out)

	if execErr != nil {
		if exitErr, ok := execErr.(*exec.ExitError); ok {
			return output, exitErr.ExitCode(), nil
		}
		return "", 1, execErr
	}
	return output, 0, nil
}

// passThrough runs the command with inherited stdio (no capture).
func passThrough(args []string) error {
	c := exec.Command(args[0], args[1:]...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		return err
	}
	return nil
}
