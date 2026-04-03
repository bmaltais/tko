package cmd

import (
	"fmt"
	"time"

	"github.com/bmaltais/tko/internal/stats"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var gainCmd = &cobra.Command{
	Use:   "gain",
	Short: "Show token savings report",
	RunE:  runGain,
}

var gainSince string
var gainTop int

func init() {
	gainCmd.Flags().StringVar(&gainSince, "since", "30d", "Time window (e.g. 7d, 24h, all)")
	gainCmd.Flags().IntVar(&gainTop, "top", 20, "Max commands to show")
}

func runGain(_ *cobra.Command, _ []string) error {
	since, err := parseSince(gainSince)
	if err != nil {
		return err
	}

	db, err := stats.Open()
	if err != nil {
		return fmt.Errorf("cannot open stats db: %w", err)
	}
	defer db.Close()

	rows, err := db.Summary(since)
	if err != nil {
		return err
	}

	rawTok, savedTok, err := db.Totals(since)
	if err != nil {
		return err
	}

	unconfigured, err := db.Unconfigured()
	if err != nil {
		return err
	}

	bold := color.New(color.Bold)
	bold.Println("\nTKO Token Savings")
	if gainSince != "all" {
		fmt.Printf("Period: last %s\n", gainSince)
	}
	fmt.Println()

	// Table header
	fmt.Printf("%-24s  %6s  %10s  %10s  %9s\n",
		"Command", "Runs", "Raw Tok", "Saved", "Reduction")
	fmt.Printf("%-24s  %6s  %10s  %10s  %9s\n",
		"───────────────────────", "──────", "──────────", "──────────", "─────────")

	limit := gainTop
	if limit > len(rows) {
		limit = len(rows)
	}
	for _, r := range rows[:limit] {
		fmt.Printf("%-24s  %6d  %10s  %10s  %8.1f%%\n",
			r.Sig,
			r.Runs,
			formatNum(r.RawTokens),
			formatNum(r.SavedTokens),
			r.ReductionPct,
		)
	}

	fmt.Printf("%-24s  %6s  %10s  %10s  %9s\n",
		"───────────────────────", "──────", "──────────", "──────────", "─────────")

	var totalReductionPct float64
	if rawTok > 0 {
		totalReductionPct = float64(savedTok) / float64(rawTok) * 100
	}
	bold.Printf("%-24s  %6s  %10s  %10s  %8.1f%%\n\n",
		"TOTAL", "",
		formatNum(rawTok),
		formatNum(savedTok),
		totalReductionPct,
	)

	// Unconfigured hint
	if len(unconfigured) > 0 {
		fmt.Print("Unconfigured (pass-through): ")
		i := 0
		for sig, runs := range unconfigured {
			if i > 0 {
				fmt.Print(", ")
			}
			fmt.Printf("%s (%d)", sig, runs)
			i++
			if i >= 5 {
				fmt.Printf("  (+%d more)", len(unconfigured)-5)
				break
			}
		}
		fmt.Println()
		topSig := topKey(unconfigured)
		color.New(color.FgCyan).Printf("\n  → tko analyze %s\n\n", topSig)
	}

	return nil
}

func parseSince(s string) (time.Time, error) {
	if s == "all" {
		return time.Time{}, nil
	}
	dur, err := time.ParseDuration(s)
	if err != nil {
		var days int
		if _, scanErr := fmt.Sscanf(s, "%dd", &days); scanErr == nil {
			return time.Now().AddDate(0, 0, -days), nil
		}
		return time.Time{}, fmt.Errorf("invalid --since value %q (use e.g. 7d, 24h, all)", s)
	}
	return time.Now().Add(-dur), nil
}

func formatNum(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}

func topKey(m map[string]int64) string {
	var best string
	var bestVal int64
	for k, v := range m {
		if v > bestVal {
			bestVal = v
			best = k
		}
	}
	return best
}
