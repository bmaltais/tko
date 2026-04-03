# TKO — Implementation Plan

**Goal**: CLI proxy tool (Go, single binary, Windows + Linux) that compresses command output to reduce LLM token consumption. Learns compression profiles per command via LLM analysis, applies them on subsequent runs.

**Cross-platform requirements**: All paths via `os.UserConfigDir()` / `os.UserCacheDir()` / `filepath`. SQLite via `modernc.org/sqlite` (pure Go, no CGO). Shell hooks for bash/zsh (Linux) and PowerShell (Windows).

---

## Phases

### Phase 1 — Scaffold [ ]
- [ ] `go mod init github.com/bmaltais/tko`
- [ ] Add dependencies: `cobra`, `modernc.org/sqlite`, `mattn/go-colorable`, `olekukonko/tablewriter`
- [ ] `main.go` entry point
- [ ] `cmd/root.go` — cobra root, proxy logic skeleton
- [ ] `cmd/analyze.go` — skeleton
- [ ] `cmd/review.go` — skeleton
- [ ] `cmd/gain.go` — skeleton
- [ ] `cmd/init.go` — skeleton
- [ ] `internal/` package stubs

### Phase 2 — Platform paths + config [ ]
- [ ] `internal/xdg/xdg.go` — OS-aware config/data/cache dirs
  - Config:  Windows `%APPDATA%\tko`       / Linux `~/.config/tko`
  - Data:    Windows `%LOCALAPPDATA%\tko`   / Linux `~/.local/share/tko`
  - Captures: `<data>/captures/<cmd-sig>/`
  - Profiles: `<config>/profiles/<cmd-sig>.json`
  - DB:       `<data>/history.db`
- [ ] `internal/config/config.go` — load `~/.config/tko/config.toml` (aggressiveness, retention, excluded cmds)

### Phase 3 — Profile schema [ ]
- [ ] `internal/profile/profile.go` — load/save JSON profile
- [ ] Profile struct with all fields (command, subcommand, version, strategies, tee_on_failure, capture_retention)
- [ ] Command signature helper: `cmdSig("cargo", "test") → "cargo-test"`

Profile JSON shape:
```json
{
  "command": "cargo",
  "subcommand": "test",
  "version": 1,
  "created_at": "...",
  "updated_at": "...",
  "analysis_runs": 1,
  "tee_on_failure": true,
  "capture_retention": 10,
  "strategies": [
    { "type": "strip_ansi" },
    { "type": "strip_blank_lines" },
    { "type": "strip_matching", "pattern": "^test .+\\.\\.\\.\\s+ok$", "reason": "passing tests" },
    { "type": "extract_summary", "patterns": ["^test result:"], "keep": true },
    { "type": "keep_matching", "pattern": "FAILED|^error\\[", "on_exit_nonzero_only": true },
    { "type": "deduplicate", "pattern": "^warning:", "max_occurrences": 3, "show_count": true }
  ]
}
```

### Phase 4 — Rule engine [ ]
All rules in `internal/rules/`. Each implements `Apply(lines []string, exitCode int) []string`.

| Rule type         | Behaviour |
|-------------------|-----------|
| `strip_ansi`      | Remove ANSI escape sequences |
| `strip_blank_lines` | Remove empty/whitespace-only lines |
| `strip_matching`  | Drop lines matching regex |
| `keep_matching`   | Keep ONLY lines matching regex (optionally only on non-zero exit) |
| `deduplicate`     | Collapse repeated matching lines, append `(×N)` |
| `extract_summary` | Keep lines matching any of the patterns (always kept) |
| `group_and_count` | Group matching lines → `<label>: N occurrences` |
| `head_tail`       | Keep first N + last M lines, insert `[... X lines omitted ...]` |
| `json_keys_only`  | For JSON output: emit only top-level keys |
| `indent_collapse` | Collapse deeply indented blocks to `<parent> (N children)` |

### Phase 5 — Capture system [ ]
- [ ] `internal/capture/capture.go`
  - `Save(cmdSig, rawOutput string)` — write timestamped `.raw` file
  - `List(cmdSig string) []CaptureFile` — list captures sorted by time
  - `Prune(cmdSig string, retention int)` — delete oldest beyond retention limit
  - `LoadRaw(path string) string`
- [ ] Capture filename format: `<data>/captures/<cmd-sig>/<unix-ts>.raw`

### Phase 6 — Stats / SQLite [ ]
- [ ] `internal/stats/stats.go`
  - `Open() *DB` — open/create `history.db`, run migrations
  - `Record(run Run)` — insert a run record
  - `Summary() []CommandStat` — aggregated per command-sig
  - `TotalSaved() (rawTok, savedTok int64)`
  
```sql
CREATE TABLE IF NOT EXISTS runs (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  command_sig       TEXT    NOT NULL,
  timestamp         TEXT    NOT NULL,
  exit_code         INTEGER NOT NULL,
  had_profile       INTEGER NOT NULL DEFAULT 0,
  raw_bytes         INTEGER NOT NULL,
  compressed_bytes  INTEGER NOT NULL,
  raw_tokens        INTEGER NOT NULL,   -- raw_bytes / 4
  compressed_tokens INTEGER NOT NULL,
  profile_version   INTEGER NOT NULL DEFAULT 0
);
```

### Phase 7 — Core proxy (hot path) [ ]
`cmd/root.go` full implementation:

```
tko <command> [args...]
```

Flow:
1. Extract command + subcommand → `cmdSig`
2. Check excluded commands list (config) → if excluded, exec transparently (no capture, no compress)
3. Run real command via `exec.Command`, capture stdout+stderr, preserve exit code
4. Load profile for `cmdSig`
5. **Profile found**: apply rules via rule engine → print compressed → log to SQLite (had_profile=1)
6. **No profile**: print raw → save capture → log to SQLite (had_profile=0)
7. If `tee_on_failure` and exit != 0: save full raw to `<data>/tee/<cmd-sig>-<ts>.log`, print path
8. Exit with original exit code

Token estimate: `len(bytes) / 4` (consistent with RTK).

### Phase 8 — tko analyze [ ]
`cmd/analyze.go`:

```
tko analyze <cmd-sig> [--dump] [--model <model>] [--key <api-key>]
```

Modes:
- **`--dump`**: print paths of all captures for `<cmd-sig>` (one per line) → Claude Code skill reads and generates profile
- **Default (API mode)**: read captures → build prompt → POST to Claude API → parse response → write profile JSON

API prompt strategy:
- Send up to 5 captures (most recent), truncated to 2000 chars each
- Ask model to return a JSON profile matching the profile schema
- Validate response, write to `<config>/profiles/<cmd-sig>.json`

Auto-detect: if `ANTHROPIC_API_KEY` not set and `--dump` not passed → error with suggestion.

### Phase 9 — tko review [ ]
`cmd/review.go`:

```
tko review <cmd-sig> [--dump] [--model <model>]
```

Like analyze, but:
- Reads pairs: `(raw, compressed)` by replaying the rule engine against stored captures
- Prompt asks: "here is what was stripped — is anything important being lost? Suggest profile adjustments."
- Merges suggestions into existing profile, bumps version, updates `updated_at` + `analysis_runs`

### Phase 10 — tko gain [ ]
`cmd/gain.go`:

```
tko gain [--since <duration>] [--top <n>]
```

Output:
```
TKO Token Savings
─────────────────────────────────────────────────────────────
Command           Runs   Raw Tok    Saved      Reduction
─────────────────────────────────────────────────────────────
cargo-test         127   612,400   551,160       89.9%
git-status          89    47,200    35,920       76.1%
─────────────────────────────────────────────────────────────
TOTAL              290   873,600   761,840       87.2%

Unconfigured (pass-through): docker-build (5), pytest (3)
→  Run: tko analyze docker-build
```

### Phase 11 — tko init [ ]
`cmd/init.go`:

```
tko init [--global] [--shell bash|zsh|pwsh]
```

- **bash/zsh**: append pre-tool-use hook to `.bashrc`/`.zshrc` that rewrites commands as `tko <cmd>`
- **pwsh (Windows)**: append to PowerShell `$PROFILE` — function `Invoke-TKO` + aliases
- `--global`: system-wide hook (Linux: `/etc/profile.d/tko.sh`)
- Print confirmation + instructions to reload shell

### Phase 12 — Claude Code skill [ ]
`C:\Users\berna\.claude\skills\larry\tko\SKILL.md`

Handles:
- `tko analyze <cmd> --dump` flow: read capture paths → generate profile JSON → write file
- `tko review <cmd> --dump` flow: read raw+compressed pairs → suggest profile refinements → write updated profile
- Interpret `tko gain` output → suggest next commands to analyze
- Detect pass-through warnings in session → proactively suggest analysis

---

## Dependency list

```
github.com/spf13/cobra           CLI framework
modernc.org/sqlite               Pure-Go SQLite (no CGO, Windows+Linux)
github.com/olekukonko/tablewriter Table rendering for gain report
github.com/fatih/color           Cross-platform color output
```

---

## File tree (final)

```
tko/
├── PLAN.md
├── go.mod
├── go.sum
├── main.go
├── cmd/
│   ├── root.go
│   ├── analyze.go
│   ├── review.go
│   ├── gain.go
│   └── init.go
└── internal/
    ├── xdg/
    │   └── xdg.go
    ├── config/
    │   └── config.go
    ├── profile/
    │   └── profile.go
    ├── rules/
    │   ├── rules.go          (interface + registry)
    │   ├── strip_ansi.go
    │   ├── strip_blank.go
    │   ├── strip_matching.go
    │   ├── keep_matching.go
    │   ├── deduplicate.go
    │   ├── extract_summary.go
    │   ├── group_count.go
    │   ├── head_tail.go
    │   ├── json_keys.go
    │   └── indent_collapse.go
    ├── capture/
    │   └── capture.go
    ├── compress/
    │   └── compress.go
    └── stats/
        └── stats.go
```

---

## Progress tracker

| Phase | Description | Status |
|-------|-------------|--------|
| 1 | Scaffold + go.mod | [x] |
| 2 | Platform paths + config | [x] |
| 3 | Profile schema | [x] |
| 4 | Rule engine | [x] |
| 5 | Capture system | [x] |
| 6 | Stats / SQLite | [x] |
| 7 | Core proxy (hot path) | [x] |
| 8 | tko analyze | [x] |
| 9 | tko review | [x] |
| 10 | tko gain | [x] |
| 11 | tko init | [x] |
| 12 | Claude Code skill | [x] |

## Remaining / Nice-to-Have
- [ ] `tko list` — show all profiles with their strategy count and last-used date
- [ ] `tko reset <cmd-sig>` — delete profile (keep captures)  
- [ ] `tko version` command
- [ ] Cross-compile Makefile (Windows + Linux binaries)
- [ ] README.md
- [ ] Real unit tests for rule engine
