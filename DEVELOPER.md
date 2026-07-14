# Developer Guide

How to extend, test, and contribute to pythro.

## Architecture

pythro is a single-file Go application using the [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI framework. The entire UI is driven by one `model` struct with an `Update`/`View` cycle.

### Core Loop

```
User Input → Update() → State Change → View() → Rendered Output
```

### View Modes

The app has 8 states managed by `viewMode`:

```go
type viewMode int

const (
    modeIntro      // Splash screen
    modeSetup      // First-run setup wizard
    modeScripts    // Script list (main menu)
    modeRunning    // Script executing
    modeOutput     // Showing results
    modeExplore    // Browsing past runs
    modePastRun    // Viewing a specific past run log
    modePreflight  // Confirming detected file paths before run
)
```

Transitions:

```
modeIntro → [any key] → modeScripts
modeSetup → [enter] through steps 0-3 → modeScripts
modeScripts → [enter] → modePreflight (if paths detected) → modeRunning → modeOutput
modeScripts → [enter] → modeRunning (if no paths) → modeOutput
modeScripts → [e] → modeExplore → [enter] → modePastRun
modeOutput → [esc] → modeScripts
modePastRun → [esc] → modeExplore
modePreflight → [enter] → modeRunning
modePreflight → [esc] → modeScripts
```

### Key Files

| File | Purpose |
|------|---------|
| `main.go` | Everything — model, update, view, config, scanner, execution |
| `.pythro.yaml` | Persistent config (auto-created on first run) |
| `scripts/` | Python scripts discovered at runtime |
| `logs/` | Per-run log files (`<script>_<timestamp>.log`) |
| `output/` | Per-script output directories (auto-created) |
| `setup.sh` | Creates venv with pip packages |

## Making Changes

### 1. Adding a New View Mode

Add a case to `viewMode`:

```go
const (
    // ... existing modes
    modeNewThing
)
```

Handle the transition in `Update()`:

```go
case "n":
    if m.view == modeScripts {
        m.view = modeNewThing
    }
```

Add the render block in `View()`:

```go
case modeNewThing:
    sb.WriteString("Your new view content\n")
    return sb.String()
```

### 2. Adding Script Parameters / Arguments

Add an `args` field to the model and a parameter input screen. Use `bubbles/textinput` for user input:

```go
import "github.com/charmbracelet/bubbles/textinput"

// In model:
args []string

// In runPythonScript:
cmd := exec.CommandContext(ctx, cfg.VenvPy, append([]string{scriptPath}, args...)...)
```

### 3. Adding New Styles

Colors are defined at the top of `main.go`:

```go
var (
    custard  = lipgloss.Color("#F5D76E")  // primary accent
    cream    = lipgloss.Color("#FFF8E7")  // text
    pieCrust = lipgloss.Color("#8B5E3C")  // borders/dividers
    // ... add yours here
)
```

Styles use lipgloss:

```go
var myStyle = lipgloss.NewStyle().
    Foreground(custard).
    Bold(true).
    Padding(0, 1)
```

### 4. Adding Python Packages to the Venv

Edit `setup.sh`:

```bash
"$VENV_DIR/bin/pip" install \
    numpy \
    pandas \
    scikit-learn \
    biopython \       # ← add here
    pysam \           # ← and here
    --quiet
```

Or update `.pythro.yaml`:

```yaml
packages:
  - numpy
  - pandas
  - biopython
  - pysam
```

### 5. Modifying the Script Path Scanner

The scanner uses regex patterns defined in `pathPatterns`:

```go
var pathPatterns = []*regexp.Regexp{
    regexp.MustCompile(`open\(\s*["']([^"']+)["']`),
    regexp.MustCompile(`(?:read_csv|read_excel)\(\s*["']([^"']+)["']`),
    // ... add more patterns
}
```

Classification logic in `classifyPath()`:

```go
func classifyPath(p string) string {
    ext := strings.ToLower(filepath.Ext(p))
    if outputExtensions[ext] {
        return "output"
    }
    if inputExtensions[ext] {
        return "input"
    }
    // ... heuristic keywords
}
```

### 6. Adding Output Directory Support to Scripts

Use the injected `PYTHRO_OUTPUT_DIR` env var in Python scripts:

```python
import os

output_dir = os.environ.get("PYTHRO_OUTPUT_DIR", "./output")
os.makedirs(output_dir, exist_ok=True)

df.to_csv(os.path.join(output_dir, "results.csv"))
```

### 7. Modifying the ASCII Art Logo

The logo is defined as string constants:

```go
var logo = `
 ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄
 ▀▄█ █▀█ █▀█ █▀▄ █▀█ ▀▄█
  ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀  ▀`
```

Use any block/braille character generator (e.g., [patorjk.com](https://patorjk.com/software/taag/)) and paste the result.

## Testing

### Local Testing

```bash
# Build
go build -o ds-runner .

# Run (requires TTY — run in your terminal)
./ds-runner

# Test with a sample script
echo 'print("hello from pythro!")' > scripts/test.py
./ds-runner
# Select test.py, verify pre-flight shows "no paths detected", run it
```

### Testing Pre-flight Detection

Create a script with file paths:

```python
#!/usr/bin/env python3
"""Test script with detected paths."""
import pandas as pd

df = pd.read_csv("data/samples.csv")
df.to_csv("output/results.csv")
```

Run pythro, select this script. The pre-flight screen should show:
```
→ input   data/samples.csv
← output  output/results.csv
```

### Cross-Compilation

Build for other platforms without leaving your machine:

```bash
# Linux amd64
GOOS=linux GOARCH=amd64 go build -o ds-runner-linux .

# Windows amd64
GOOS=windows GOARCH=amd64 go build -o runner.exe .

# macOS ARM (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -o ds-runner-mac .
```

### GitHub Actions CI

The workflow at `.github/workflows/test.yml` runs on every push:

```yaml
on:
  push:
  workflow_dispatch:  # manual trigger
```

It tests on 3 platforms in parallel:

| Job | Runner | Binary | Venv Path |
|-----|--------|--------|-----------|
| `test-windows` | `windows-latest` | `runner.exe` | `venv\Scripts\python.exe` |
| `test-macos` | `macos-latest` | `ds-runner` | `venv/bin/python` |
| `test-linux` | `ubuntu-latest` | `ds-runner` | `venv/bin/python` |

Each job:
1. Installs Go 1.22 + Python 3.12
2. Builds the binary
3. Creates a venv with numpy/pandas/scikit-learn
4. Launches the app for 3 seconds, then kills it
5. Verifies `runner_audit.log` was created

### Triggering CI Manually

1. Go to **Actions** tab on GitHub
2. Click **CI** in the left sidebar
3. Click **Run workflow** → select `main` branch → **Run workflow**
4. Watch the logs in real time

## Security Model

pythro runs Python scripts inside a sandboxed environment with these guardrails:

| Guardrail | Implementation |
|-----------|---------------|
| **Venv lock** | Hardcoded path to `venv/bin/python` — never system Python |
| **Path traversal** | `filepath.Clean` + prefix check blocks `../../etc/passwd` |
| **Timeout** | `context.WithTimeout` kills scripts after `MaxExecMinutes` |
| **Permission check** | Verifies binary is executable (`mode & 0111`) on startup |
| **Directory auto-create** | `os.MkdirAll` ensures `scripts/`, `logs/`, `output/` exist |
| **Output isolation** | Per-script output dirs prevent file conflicts |
| **Env var injection** | `PYTHRO_OUTPUT_DIR` and `PYTHRO_SCRIPT_DIR` passed to script |
| **Audit trail** | Every execution logged with timestamp, script, status |

## Debugging

### App won't start

```bash
# Check if venv exists
ls -la venv/bin/python

# Check if scripts exist
ls scripts/*.py

# Check config
cat .pythro.yaml

# Run with verbose logging
tail -f runner_audit.log
```

### Script fails silently

Check the per-run log:

```bash
ls logs/
cat logs/<script>_<timestamp>.log
```

Or from the TUI: press `e` to explore past runs, select the failed run.

### Pre-flight not detecting paths

The scanner uses regex, not AST parsing. It catches:
- `open("file.csv")` ✓
- `pd.read_csv("file.fasta")` ✓
- `df.to_csv("output/results.csv")` ✓

It misses:
- Dynamic paths from variables ✓ (partially — via sys.argv)
- Paths built with `os.path.join()` ✓ (partially)
- Paths from command-line args ✓ (via argparse pattern)

### Build fails

```bash
# Clean and rebuild
go clean
go mod tidy
go build -o ds-runner .

# Check for Go version issues
go version  # need >= 1.22
```

## Contributing

1. Fork the repo
2. Create a feature branch (`git checkout -b my-feature`)
3. Add your script to `scripts/` with a docstring description
4. Test locally (`make run`)
5. Push — CI will test on Windows, macOS, and Linux
6. Open a PR
