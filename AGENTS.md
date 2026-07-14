# AGENTS.md

This file provides context for AI coding agents working on this repository.

## Project Overview

**pythro** is a terminal-based Python script runner built with [Bubble Tea](https://github.com/charmbracelet/bubbletea). It targets biologists who need to run scripts safely without CLI setup. Single binary, no dependencies.

- **Language:** Go 1.22+
- **TUI Framework:** Bubble Tea + Lipgloss + Bubbles
- **Config:** `.pythro.yaml` (YAML)
- **Repo:** `https://github.com/embr-labs/pythro`

## Build & Run

```bash
make setup   # create venv + install pip packages (first time only)
make run     # build and launch
go build -o ds-runner .  # build only
go vet ./...             # lint check
```

## Architecture

Single-file Go app. All logic in `main.go`.

### Key Components

| Component | Purpose |
|-----------|---------|
| `main.go` | TUI model, update loop, views, config, scanner, execution |
| `.pythro.yaml` | Persistent config (auto-created on first run) |
| `scripts/` | User Python scripts (auto-scanned) |
| `logs/` | Per-run log files |
| `output/` | Per-script output directories |
| `setup.sh` | Venv creation with pip packages |

### View Modes

```
modeIntro      → Splash screen (logo + env info)
modeSetup      → First-run wizard (Python check → configure → install → done)
modeScripts    → Script browser (main menu)
modePreflight  → Pre-run confirmation (shows detected I/O paths)
modeRunning    → Script executing (spinner)
modeOutput     → Showing script results (scrollable)
modeExplore    → Browsing past runs list
modePastRun    → Viewing a specific run's log
modeInfo       → Keyboard shortcuts + about (press 'i')
```

### Transitions

```
Intro → [any key] → Scripts
Setup → [enter] through steps → Scripts
Scripts → [enter] → Preflight (if paths detected) → Running → Output
Scripts → [enter] → Running (no paths) → Output
Scripts → [e] → Explore → [enter] → PastRun
Scripts → [i] → Info → [esc/i] → Scripts
Output → [esc] → Scripts
PastRun → [esc] → Explore
```

## Code Conventions

- **Colors:** custard `#F5D76E`, cream `#FFF8E7`, golden `#D4A017`, pieCrust `#8B5E3C`
- **Styles:** use lipgloss, define at top of file
- **Naming:** camelCase for Go, snake_case for YAML/Python
- **No comments** unless requested
- **Errors:** log to audit log, don't crash the TUI

## Adding Features

### New View Mode

1. Add to `viewMode` const block
2. Add key handler in `Update()` case switch
3. Add rendering in `View()` case switch
4. Add hint text at bottom of view

### New Key Binding

Find the `case "key":` block in `Update()`. Add handler for the relevant `m.view`.

### Modifying Script Scanner

Regex patterns in `pathPatterns` slice. Classification in `classifyPath()`.

### Output Directory

Scripts receive `PYTHRO_OUTPUT_DIR` env var. Use `os.environ.get("PYTHRO_OUTPUT_DIR", "./output")` in Python.

## Testing

- Cross-platform CI: `.github/workflows/test.yml` (Windows, macOS, Linux)
- Manual: `go build -o ds-runner . && ./ds-runner`
- Create test script: `echo 'print("hello")' > scripts/test.py`

## Git

- Branch: `main`
- Commit style: `feat:`, `fix:`, `chore:`
- Push: `git push origin main`
