// Package xdg provides OS-aware paths for config, data, and cache directories.
// Windows: %APPDATA%\tko (config), %LOCALAPPDATA%\tko (data)
// Linux:   ~/.config/tko (config), ~/.local/share/tko (data)
package xdg

import (
	"os"
	"path/filepath"
	"runtime"
)

const appName = "tko"

// ConfigDir returns the directory for profile JSON files and config.toml.
func ConfigDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, appName)
	}
	return filepath.Join(mustHome(), ".config", appName)
}

// DataDir returns the directory for captures, history.db, and tee files.
func DataDir() string {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, appName)
		}
	}
	// Linux / macOS
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, appName)
	}
	return filepath.Join(mustHome(), ".local", "share", appName)
}

// ProfilesDir returns the directory containing per-command profile JSON files.
func ProfilesDir() string { return filepath.Join(ConfigDir(), "profiles") }

// CapturesDir returns the root directory for raw output captures.
func CapturesDir() string { return filepath.Join(DataDir(), "captures") }

// TeeDir returns the directory where full raw outputs are saved on failure.
func TeeDir() string { return filepath.Join(DataDir(), "tee") }

// DBPath returns the path to history.db.
func DBPath() string { return filepath.Join(DataDir(), "history.db") }

// ConfigFile returns the path to config.toml.
func ConfigFile() string { return filepath.Join(ConfigDir(), "config.toml") }

func mustHome() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}
