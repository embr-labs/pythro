# Developer Guide

How to extend, test, and contribute to pythro.

## Architecture

pythro is a single-file Go application using the [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI framework. The entire UI is driven by one `model` struct with an `Update`/`View` cycle.

### Core Loop

```
User Input → Update() → State Change → View() → Rendered Output
```

### View Modes

The app has 6 states managed by `viewMode`:

```go
type viewMode int

const (
    modeIntro    // Splash screen
    modeScripts  // Script list (main menu)
    modeRunning  // Script executing
    modeOutput   // Showing results
    modeExplore  // Browsing past runs
    modePastRun  // Viewing a specific past run log
)
```

Transitions:

```
modeIntro → [any key] → modeScripts
modeScripts → [enter] → modeRunning → modeOutput
modeScripts → [e] → modeExplore → [enter] → modePastRun
modeOutput → [esc] → modeScripts
modePastRun → [esc] → modeExplore
modeExplore → [esc] → modeScripts
```

### Key Files

| File | Purpose |
|------|---------|
| `main.go` | Everything — model, update, view, config, script execution |
| `scripts/` | Python scripts discovered at runtime |
| `logs/` | Per-run log files (`<script>_<timestamp>.log`) |
| `output/` | Files created by Python scripts |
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

### 2. Adding Script Arguments / Parameters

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

### 4. Adding a New Python Package to the Venv

Edit `setup.sh`:

```bash
"$VENV_DIR/bin/pip" install \
    numpy \
    pandas \
    scikit-learn \
    matplotlib \
    scipy \
    biopython \       # ← add here
    pysam \           # ← and here
    --quiet
```

Or for project-specific deps, create `requirements.txt`:

```bash
echo "biopython>=1.80" >> requirements.txt
echo "pysam>=0.21" >> requirements.txt
"$VENV_DIR/bin/pip" install -r requirements.txt
```

### 5. Modifying the ASCII Art Logo

The logo is defined as string constants:

```go
var logo = `
 ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄
 ▀▄█ █▀█ █▀█ █▀▄ █▀█ ▀▄█
  ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀  ▀`
```

Use any block/braille character generator (e.g., [patorjk.com](https://patorjk.com/software/taag/)) and paste the result.

### 6. Changing the Color Scheme

Update the color variables:

```go
var (
    custard  = lipgloss.Color("#YOUR_PRIMARY")
    cream    = lipgloss.Color("#YOUR_TEXT")
    pieCrust = lipgloss.Color("#YOUR_BORDER")
    dim      = lipgloss.Color("#YOUR_DIM_TEXT")
    dark     = lipgloss.Color("#YOUR_BACKGROUND")
)
```

## Testing

### Local Testing

```bash
# Build
go build -o ds-runner .

# Run (requires TTY — run in your terminal, not via a tool)
./ds-runner

# Run with a test script
echo 'print("hello from pythro!")' > scripts/test.py
./ds-runner
# Select test.py, verify output appears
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

### Testing on a Real Windows Machine

Use a free cloud VM to test the Windows build interactively:

**Option A: TestMu AI (free tier)**
1. Sign up at testmu.ai
2. Launch a Windows 10/11 VM in your browser
3. Open PowerShell, install Go + Python
4. Clone the repo, `go build -o runner.exe .`, run it

**Option B: GitHub Codespaces**
1. Create a codespace from the repo
2. It runs Linux, but you can cross-compile for Windows:
   ```bash
   GOOS=windows GOARCH=amd64 go build -o runner.exe .
   ```
3. Download `runner.exe` and run it on any Windows machine

## Security Model

pythro runs Python scripts inside a sandboxed environment with these guardrails:

| Guardrail | Implementation |
|-----------|---------------|
| **Venv lock** | Hardcoded path to `venv/bin/python` — never system Python |
| **Path traversal** | `filepath.Clean` + prefix check blocks `../../etc/passwd` |
| **Timeout** | `context.WithTimeout` kills scripts after `MaxExecMinutes` |
| **Permission check** | Verifies binary is executable (`mode & 0111`) on startup |
| **Directory auto-create** | `os.MkdirAll` ensures `scripts/` and `logs/` exist |
| **Audit trail** | Every execution logged with timestamp, script, status |

## Debugging

### App won't start

```bash
# Check if venv exists
ls -la venv/bin/python

# Check if scripts exist
ls scripts/*.py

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
