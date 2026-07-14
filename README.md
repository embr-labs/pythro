# pythro

A terminal-based Python script runner written for people who want a basic UI for running scripts. Pick a script, press enter, get results. No CLI flags, no environment setup, no friction.

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) — compiles to a single binary with zero dependencies.

> Written entirely by [Kimi 2.7](https://kimi.com) and [GLM-5.2](https://z.ai).
> Human in the loop: [5ydau](https://github.com/5ydau).

## Installation

### Prerequisites

- **Go 1.22+** — [install guide](https://go.dev/doc/install)
- **Python 3.9+** — [install guide](https://www.python.org/downloads/)

### Quick Install

```bash
git clone https://github.com/embr-labs/pythro.git
cd pythro
make setup   # creates venv + installs packages (one time)
make run     # build and launch
```

### Manual Install

```bash
git clone https://github.com/embr-labs/pythro.git
cd pythro

# Create Python environment
python3 -m venv venv
./venv/bin/pip install numpy pandas scikit-learn matplotlib scipy

# Build and run
go build -o ds-runner .
./ds-runner
```

### First Run

On first launch, pythro detects no virtual environment and opens a **setup wizard**:

1. **Python check** — verifies python3 is available and shows version
2. **Select packages** — checkbox list of common packages (numpy, pandas, scikit-learn, etc.)
3. **Script directory** — confirm where to find your `.py` files
4. **Install** — creates venv, installs selected packages, saves config to `.pythro.yaml`

Press `esc` at any step to return to the script menu. Press `s` from the menu to re-run the wizard later.

### Config File

pythro saves settings to `.pythro.yaml`:

```yaml
script_dir: ./scripts
venv_path: ./venv/bin/python
log_file: ./runner_audit.log
run_log_dir: ./logs
output_dir: ./output
max_exec_minutes: 10
packages:
  - numpy
  - pandas
  - scikit-learn
  - matplotlib
  - scipy
```

Edit this file to change defaults without re-running setup.

## What It Does

pythro scans a `scripts/` directory for `.py` files and presents them in a clean terminal UI. Before running a script, it scans for file paths and shows a **pre-flight check** so you can confirm inputs/outputs.

### Features

- **Setup wizard** — first-run guided configuration
- **Splash screen** — branding + env overview on launch
- **Script browser** — arrow-key navigation with auto-detected descriptions from docstrings
- **Pre-flight check** — detects file paths in scripts before running, shows inputs/outputs
- **Output management** — auto-creates `output/<script_name>/` and injects `PYTHRO_OUTPUT_DIR` env var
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
| `enter` | Select / run / confirm |
| `e` | Explore past runs |
| `s` | Re-run setup wizard |
| `i` | Show info / shortcuts |
| `tab` | Switch field (setup wizard) |
| `esc` | Go back |
| `q` | Quit |

## Adding Scripts

Drop any `.py` file into `scripts/`. pythro auto-detects descriptions from the first docstring or comment block:

```python
#!/usr/bin/env python3
"""Calculate GC content across FASTA sequences."""
import sys
# ... your code here
```

### Pre-flight Path Detection

Before running, pythro scans your script for file paths using regex patterns:

- `open("path")` / `open('path')`
- `pd.read_csv("path")`, `to_csv("path")`, etc.
- Hardcoded paths with known extensions (`.csv`, `.fasta`, `.bam`, `.vcf`, etc.)
- `argparse` file arguments

Detected paths are classified as **input** or **output** and shown for confirmation. Output paths are redirected to `output/<script_name>/`.

### Using the Output Directory

In your scripts, use the injected environment variable:

```python
import os

output_dir = os.environ.get("PYTHRO_OUTPUT_DIR", "./output")
os.makedirs(output_dir, exist_ok=True)

# Save outputs here
df.to_csv(os.path.join(output_dir, "results.csv"))
plt.savefig(os.path.join(output_dir, "plot.png"))
```

## Project Structure

```
pythro/
├── main.go              # TUI application (Bubble Tea)
├── .pythro.yaml         # Configuration (auto-created on first run)
├── scripts/             # Drop .py files here
│   ├── generate_report.py
│   ├── data_cleanup.py
│   └── train_model.py
├── logs/                # Per-run log files (auto-created)
├── output/              # Script output (auto-created per script)
│   ├── generate_report/
│   ├── data_cleanup/
│   └── train_model/
├── venv/                # Python virtual environment
├── setup.sh             # Creates venv with data science libs
├── Makefile             # build / setup / run / clean
├── runner_audit.log     # Global audit log
└── .github/workflows/
    └── test.yml         # CI for Windows, macOS, Linux
```

## Virtual Testing with GitHub Actions

Every push triggers CI on Windows, macOS, and Linux. The workflow:

1. Builds the Go binary natively on each OS
2. Creates a Python venv with numpy/pandas/scikit-learn
3. Launches the app and verifies it starts without crashing
4. Checks that the audit log was created

### Running Tests Manually

Go to the repo's **Actions** tab → **CI** → **Run workflow** to trigger a manual test on all three platforms.

### Testing on a Real Windows Machine (Free)

Use [TestMu AI](https://testmu.ai) for a free browser-based Windows VM:

1. Sign up for free tier
2. Launch a Windows 10/11 VM
3. Open PowerShell, pull the repo
4. `go build -o runner.exe . && .\runner.exe`

## License

MIT
