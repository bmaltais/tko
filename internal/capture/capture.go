// Package capture handles saving and loading raw command output.
package capture

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/bmaltais/tko/internal/xdg"
)

const maxCaptureBytes = 100 * 1024 // 100KB per capture

// CaptureFile holds metadata about a stored capture.
type CaptureFile struct {
	Path      string
	Timestamp time.Time
	Sig       string
}

// Save writes raw output to a timestamped file under captures/<sig>/.
// Enforces a 100KB cap (truncates with a marker if exceeded).
// After saving, prunes to retain the last `retention` files.
func Save(sig, raw string, retention int) (string, error) {
	dir := filepath.Join(xdg.CapturesDir(), sig)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	content := raw
	if len(content) > maxCaptureBytes {
		content = content[:maxCaptureBytes] + "\n[... capture truncated at 100KB ...]"
	}

	ts := time.Now().UTC().UnixNano()
	path := filepath.Join(dir, fmt.Sprintf("%d.raw", ts))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}

	// Prune old captures.
	_ = Prune(sig, retention)
	return path, nil
}

// List returns all captures for a sig, sorted oldest-first.
func List(sig string) ([]CaptureFile, error) {
	dir := filepath.Join(xdg.CapturesDir(), sig)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var files []CaptureFile
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".raw" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, CaptureFile{
			Path:      filepath.Join(dir, e.Name()),
			Timestamp: info.ModTime(),
			Sig:       sig,
		})
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Timestamp.Before(files[j].Timestamp)
	})
	return files, nil
}

// Prune removes the oldest captures beyond `retention` count.
func Prune(sig string, retention int) error {
	if retention <= 0 {
		retention = 10
	}
	files, err := List(sig)
	if err != nil || len(files) <= retention {
		return err
	}
	for _, f := range files[:len(files)-retention] {
		_ = os.Remove(f.Path)
	}
	return nil
}

// LoadRaw reads and returns the raw content of a capture file.
func LoadRaw(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ListAllSigs returns all command sigs that have captures on disk.
func ListAllSigs() ([]string, error) {
	dir := xdg.CapturesDir()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sigs []string
	for _, e := range entries {
		if e.IsDir() {
			sigs = append(sigs, e.Name())
		}
	}
	return sigs, nil
}

// SaveTee writes the full raw output to the tee directory on failure.
// Returns the path written.
func SaveTee(sig, raw string) (string, error) {
	dir := xdg.TeeDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ts := time.Now().UTC().UnixNano()
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.log", sig, ts))
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
