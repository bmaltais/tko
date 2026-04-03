package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Install tko shell hook for transparent AI agent integration",
	RunE:  runInit,
}

var initGlobal bool
var initShell string
var initDryRun bool

func init() {
	initCmd.Flags().BoolVar(&initGlobal, "global", false, "Install system-wide (Linux: /etc/profile.d/tko.sh)")
	initCmd.Flags().StringVar(&initShell, "shell", "", "Shell type: bash, zsh, pwsh (auto-detected if omitted)")
	initCmd.Flags().BoolVar(&initDryRun, "dry-run", false, "Print what would be written without modifying files")
}

func runInit(_ *cobra.Command, _ []string) error {
	shell := initShell
	if shell == "" {
		shell = detectShell()
	}

	tkoPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot determine tko path: %w", err)
	}

	switch shell {
	case "bash", "zsh":
		return installPOSIXHook(shell, tkoPath)
	case "pwsh", "powershell":
		return installPowerShellHook(tkoPath)
	default:
		return fmt.Errorf("unknown shell %q — use --shell bash|zsh|pwsh", shell)
	}
}

const posixHook = `
# tko — Token Killer hook (added by tko init)
tko_preexec() {
  # Pass-through: tko sub-commands, excluded commands, empty input.
  case "$1" in
    tko\ *|tko) return ;;
  esac
}

# Alias common commands through tko.
# Edit this list to add/remove commands.
for _tko_cmd in git cargo npm npx pnpm pytest docker kubectl ls tree grep; do
  alias $_tko_cmd="tko $_tko_cmd"
done
unset _tko_cmd
# end tko hook
`

const pwshHook = `
# tko — Token Killer hook (added by tko init)
function Invoke-TKO {
    param([Parameter(ValueFromRemainingArguments)][string[]]$Args)
    & "%s" @Args
}

# Alias common commands through tko.
# Edit this list to add/remove commands.
foreach ($cmd in @("git","cargo","npm","npx","pnpm","pytest","docker","kubectl")) {
    Set-Alias -Name $cmd -Value Invoke-TKO -Scope Global -Force
}
# end tko hook
`

func installPOSIXHook(shell, tkoPath string) error {
	var rcFile string
	if initGlobal {
		rcFile = "/etc/profile.d/tko.sh"
	} else {
		home, _ := os.UserHomeDir()
		rcFile = filepath.Join(home, "."+shell+"rc")
	}

	snippet := fmt.Sprintf("\nexport TKO_PATH=%q\n%s", tkoPath, posixHook)

	if initDryRun {
		fmt.Printf("[dry-run] Would append to %s:\n%s\n", rcFile, snippet)
		return nil
	}

	// Check if already installed.
	existing, _ := os.ReadFile(rcFile)
	if strings.Contains(string(existing), "tko — Token Killer hook") {
		color.New(color.FgYellow).Printf("[tko] hook already present in %s\n", rcFile)
		return nil
	}

	f, err := os.OpenFile(rcFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", rcFile, err)
	}
	defer f.Close()

	if _, err := f.WriteString(snippet); err != nil {
		return err
	}

	color.New(color.FgGreen).Printf("[tko] hook installed in %s\n", rcFile)
	fmt.Printf("Reload with:  source %s\n", rcFile)
	return nil
}

func installPowerShellHook(tkoPath string) error {
	profilePath, err := getPSProfile()
	if err != nil {
		return err
	}

	snippet := fmt.Sprintf(pwshHook, tkoPath)

	if initDryRun {
		fmt.Printf("[dry-run] Would append to %s:\n%s\n", profilePath, snippet)
		return nil
	}

	existing, _ := os.ReadFile(profilePath)
	if strings.Contains(string(existing), "tko — Token Killer hook") {
		color.New(color.FgYellow).Printf("[tko] hook already present in %s\n", profilePath)
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(profilePath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(profilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", profilePath, err)
	}
	defer f.Close()
	if _, err := f.WriteString(snippet); err != nil {
		return err
	}

	color.New(color.FgGreen).Printf("[tko] hook installed in %s\n", profilePath)
	fmt.Println("Reload with:  . $PROFILE")
	return nil
}

func getPSProfile() (string, error) {
	out, err := exec.Command("pwsh", "-NoProfile", "-Command", "$PROFILE").Output()
	if err != nil {
		// Fallback path.
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1"), nil
	}
	return strings.TrimSpace(string(out)), nil
}

func detectShell() string {
	if runtime.GOOS == "windows" {
		return "pwsh"
	}
	shell := os.Getenv("SHELL")
	if strings.Contains(shell, "zsh") {
		return "zsh"
	}
	return "bash"
}
