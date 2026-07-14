# pythro

A terminal-based Python script runner built for biologists who aren't data scientists. Pick a script, press enter, get results. No CLI flags, no environment setup, no friction.

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) — compiles to a single binary with zero dependencies.

## Quick Start

```bash
# 1. Create the Python virtual environment (one time)
make setup

# 2. Run
make run
```

Or manually:

```bash
bash setup.sh
go build -o ds-runner .
./ds-runner
```

## What It Does

pythro scans a `scripts/` directory for `.py` files and presents them in a clean terminal UI. Select a script, press enter, and it runs inside an isolated Python virtual environment. Every run is logged.

### Features

- **Splash screen** — branding + env overview on launch
- **Script browser** — arrow-key navigation with auto-detected descriptions from docstrings
- **Isolated execution** — runs via `venv/bin/python`, never system Python
- **Per-run logs** — every execution saved to `logs/<script>_<timestamp>.log`
- **Clickable hyperlinks** — log paths render as OSC 8 links in modern terminals
- **Explore past runs** — browse history with status, timestamps, and full log viewer
- **Cross-platform** — works on macOS, Linux, and Windows
- **Audit trail** — all activity logged to `runner_audit.log`

### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `↑` / `k` | Navigate up |
| `↓` / `j` | Navigate down |
| `enter` | Select / run |
| `e` | Explore past runs |
| `esc` | Go back |
| `q` | Quit |

## Project Structure

```
pythro/
├── main.go              # TUI application (Bubble Tea)
├── scripts/             # Drop .py files here
│   ├── generate_report.py
│   ├── data_cleanup.py
│   └── train_model.py
├── logs/                # Per-run log files (auto-created)
├── output/              # Script output files
├── venv/                # Python virtual environment
├── setup.sh             # Creates venv with data science libs
├── Makefile             # build / setup / run / clean
├── runner_audit.log     # Global audit log
└── .github/workflows/
    └── test.yml         # CI for Windows, macOS, Linux
```

## Adding Scripts

Drop any `.py` file into `scripts/`. pythro auto-detects descriptions from the first docstring or comment block:

```python
#!/usr/bin/env python3
"""Calculate GC content across FASTA sequences."""
import sys
# ... your code here
```

Supported description formats:

```python
"""Single line description"""

'''
Multi line
description
'''

# Single comment line description
```

## Configuration

Edit the `Config` struct in `main.go`:

```go
cfg := Config{
    ScriptDir:      filepath.Join(selfDir, "scripts"),
    VenvPy:         venvPython(selfDir),
    LogFile:        filepath.Join(selfDir, "runner_audit.log"),
    RunLogDir:      filepath.Join(selfDir, "logs"),
    MaxExecMinutes: 10,  // timeout per script
}
```

## Virtual Testing with GitHub Actions

Every push triggers CI on Windows, macOS, and Linux. The workflow:

1. Builds the Go binary natively on each OS
2. Creates a Python venv with numpy/pandas/scikit-learn
3. Launches the app and verifies it starts without crashing
4. Checks that the audit log was created

### Running Tests Manually

Go to the repo's **Actions** tab → **CI** → **Run workflow** to trigger a manual test on all three platforms.

### What the CI Validates

| Check | Windows | macOS | Linux |
|-------|---------|-------|-------|
| Go build | `runner.exe` | `ds-runner` | `ds-runner` |
| Venv creation | `venv\Scripts\python.exe` | `venv/bin/python` | `venv/bin/python` |
| App launch | 3s timeout | 3s timeout | 5s timeout |
| Audit log | `runner_audit.log` exists | same | same |

### Testing on a Real Windows Machine (Free)

Use [TestMu AI](https://testmu.ai) for a free browser-based Windows VM:

1. Sign up for free tier
2. Launch a Windows 10/11 VM
3. Open PowerShell, pull the repo
4. `go build -o runner.exe . && .\runner.exe`

## Extending pythro

See [DEVELOPER.md](DEVELOPER.md) for the full developer guide.

## License

MIT
