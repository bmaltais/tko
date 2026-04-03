// Package stats manages the SQLite history database for token savings tracking.
package stats

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/bmaltais/tko/internal/xdg"
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS runs (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  command_sig       TEXT    NOT NULL,
  timestamp         TEXT    NOT NULL,
  exit_code         INTEGER NOT NULL,
  had_profile       INTEGER NOT NULL DEFAULT 0,
  raw_bytes         INTEGER NOT NULL,
  compressed_bytes  INTEGER NOT NULL,
  raw_tokens        INTEGER NOT NULL,
  compressed_tokens INTEGER NOT NULL,
  profile_version   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_runs_sig ON runs(command_sig);
CREATE INDEX IF NOT EXISTS idx_runs_ts  ON runs(timestamp);
`

// Run represents one recorded command execution.
type Run struct {
	CommandSig       string
	ExitCode         int
	HadProfile       bool
	RawBytes         int
	CompressedBytes  int
	RawTokens        int
	CompressedTokens int
	ProfileVersion   int
}

// CommandStat is the aggregated savings for one command signature.
type CommandStat struct {
	Sig              string
	Runs             int64
	RawTokens        int64
	CompressedTokens int64
	SavedTokens      int64
	ReductionPct     float64
	HadProfile       int64
}

// DB wraps the SQLite connection.
type DB struct {
	db *sql.DB
}

// Open opens (or creates) the history database and runs migrations.
func Open() (*DB, error) {
	path := xdg.DBPath()
	if err := os.MkdirAll(xdg.DataDir(), 0o755); err != nil {
		return nil, fmt.Errorf("stats: create data dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("stats: open db: %w", err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("stats: migrate: %w", err)
	}
	return &DB{db: db}, nil
}

// Close closes the database connection.
func (d *DB) Close() { _ = d.db.Close() }

// Record inserts a run record.
func (d *DB) Record(r Run) error {
	hadProfile := 0
	if r.HadProfile {
		hadProfile = 1
	}
	_, err := d.db.Exec(`
		INSERT INTO runs (command_sig, timestamp, exit_code, had_profile,
		                  raw_bytes, compressed_bytes, raw_tokens, compressed_tokens, profile_version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.CommandSig,
		time.Now().UTC().Format(time.RFC3339),
		r.ExitCode,
		hadProfile,
		r.RawBytes,
		r.CompressedBytes,
		r.RawTokens,
		r.CompressedTokens,
		r.ProfileVersion,
	)
	return err
}

// Summary returns aggregated stats per command sig, ordered by tokens saved desc.
func (d *DB) Summary(since time.Time) ([]CommandStat, error) {
	rows, err := d.db.Query(`
		SELECT
			command_sig,
			COUNT(*) as runs,
			SUM(raw_tokens) as raw_tokens,
			SUM(compressed_tokens) as compressed_tokens,
			SUM(had_profile) as had_profile
		FROM runs
		WHERE timestamp >= ?
		GROUP BY command_sig
		ORDER BY SUM(raw_tokens - compressed_tokens) DESC
	`, since.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []CommandStat
	for rows.Next() {
		var s CommandStat
		if err := rows.Scan(&s.Sig, &s.Runs, &s.RawTokens, &s.CompressedTokens, &s.HadProfile); err != nil {
			return nil, err
		}
		s.SavedTokens = s.RawTokens - s.CompressedTokens
		if s.RawTokens > 0 {
			s.ReductionPct = float64(s.SavedTokens) / float64(s.RawTokens) * 100
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}

// Unconfigured returns command sigs that have runs but no profile (pass-through only).
func (d *DB) Unconfigured() (map[string]int64, error) {
	rows, err := d.db.Query(`
		SELECT command_sig, COUNT(*) as runs
		FROM runs
		WHERE had_profile = 0
		GROUP BY command_sig
		ORDER BY runs DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[string]int64{}
	for rows.Next() {
		var sig string
		var count int64
		if err := rows.Scan(&sig, &count); err != nil {
			return nil, err
		}
		result[sig] = count
	}
	return result, rows.Err()
}

// Totals returns overall raw and saved token counts.
func (d *DB) Totals(since time.Time) (rawTok, savedTok int64, err error) {
	err = d.db.QueryRow(`
		SELECT COALESCE(SUM(raw_tokens), 0), COALESCE(SUM(raw_tokens - compressed_tokens), 0)
		FROM runs WHERE timestamp >= ?
	`, since.UTC().Format(time.RFC3339)).Scan(&rawTok, &savedTok)
	return
}
