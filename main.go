package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"gopkg.in/yaml.v3"
)

// ─── Config ────────────────────────────────────────────────────────────

type Config struct {
	ScriptDir      string   `yaml:"script_dir"`
	VenvPy         string   `yaml:"venv_path"`
	LogFile        string   `yaml:"log_file"`
	RunLogDir      string   `yaml:"run_log_dir"`
	OutputDir      string   `yaml:"output_dir"`
	MaxExecMinutes int      `yaml:"max_exec_minutes"`
	Packages       []string `yaml:"packages"`
}

var defaultConfig = Config{
	ScriptDir:      "./scripts",
	VenvPy:         "./venv/bin/python",
	LogFile:        "./runner_audit.log",
	RunLogDir:      "./logs",
	OutputDir:      "./output",
	MaxExecMinutes: 10,
	Packages:       []string{"numpy", "pandas", "scikit-learn", "matplotlib", "scipy"},
}

type pkgOption struct {
	name string
	desc string
}

var availablePackages = []pkgOption{
	{"numpy", "numerical computing"},
	{"pandas", "data analysis & tables"},
	{"scikit-learn", "machine learning"},
	{"matplotlib", "plotting & charts"},
	{"scipy", "scientific computing"},
	{"biopython", "bioinformatics"},
	{"pysam", "BAM/VCF/FASTA handling"},
	{"seaborn", "statistical visualization"},
	{"statsmodels", "statistical models"},
	{"requests", "HTTP requests"},
}

func configPath() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), ".pythro.yaml")
}

func loadConfig() Config {
	cfg := defaultConfig
	data, err := os.ReadFile(configPath())
	if err != nil {
		return cfg
	}
	_ = yaml.Unmarshal(data, &cfg)
	return cfg
}

func saveConfig(cfg Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0644)
}

// ─── Colors ────────────────────────────────────────────────────────────

var (
	custard  = lipgloss.Color("#F5D76E")
	cream    = lipgloss.Color("#FFF8E7")
	golden   = lipgloss.Color("#D4A017")
	pieCrust = lipgloss.Color("#8B5E3C")
	dim      = lipgloss.Color("#887755")
	dark     = lipgloss.Color("#1A1510")
	errRed   = lipgloss.Color("#FF4444")
	greenOk  = lipgloss.Color("#6BCB77")
)

// ─── Styles ────────────────────────────────────────────────────────────

var (
	custardBold   = lipgloss.NewStyle().Foreground(custard).Bold(true)
	creamBold     = lipgloss.NewStyle().Foreground(cream).Bold(true)
	goldenBold    = lipgloss.NewStyle().Foreground(golden).Bold(true)
	selectedStyle = lipgloss.NewStyle().Foreground(custard).Bold(true)
	normalStyle   = lipgloss.NewStyle().Foreground(cream)
	descStyle     = lipgloss.NewStyle().Foreground(dim)
	errorStyle    = lipgloss.NewStyle().Foreground(errRed).Bold(true)
	okStyle       = lipgloss.NewStyle().Foreground(greenOk).Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(dim).Italic(true)
	hintStyle     = lipgloss.NewStyle().Foreground(dim)
	divider       = lipgloss.NewStyle().Foreground(pieCrust).Render(strings.Repeat("─", 56))
)

// ─── ASCII Art ─────────────────────────────────────────────────────────

var logo = "PYTHRO"

// ─── View modes ────────────────────────────────────────────────────────

type viewMode int

const (
	modeIntro viewMode = iota
	modeSetup
	modeScripts
	modeRunning
	modeOutput
	modeExplore
	modePastRun
	modePreflight
	modeInfo
)

// ─── Script info ──────────────────────────────────────────────────────

type scriptInfo struct {
	name        string
	description string
}

// ─── Detected paths from script analysis ───────────────────────────────

type detectedPath struct {
	path string
	kind string // "input" or "output"
}

// ─── Past run info ─────────────────────────────────────────────────────

type pastRun struct {
	fileName string
	script   string
	status   string
	time     string
}

// ─── Script path scanner (regex-based) ─────────────────────────────────

var pathPatterns = []*regexp.Regexp{
	// open("path") or open('path')
	regexp.MustCompile(`open\(\s*["']([^"']+)["']`),
	// pd.read_csv("path"), read_excel, etc.
	regexp.MustCompile(`(?:read_csv|read_excel|read_table|read_fasta|read_bam)\(\s*["']([^"']+)["']`),
	// .write("path") or to_csv, to_excel
	regexp.MustCompile(`(?:to_csv|to_excel|to_json|to_parquet)\(\s*["']([^"']+)["']`),
	// Hardcoded file paths with known extensions
	regexp.MustCompile(`["']([^\s"']*\.(?:csv|tsv|fasta|fa|fastq|fq|bam|sam|vcf|bed|gff|gtf|json|xlsx|txt|pkl|parquet|h5|hdf5))["']`),
	// argparse add_argument with type=file patterns
	regexp.MustCompile(`add_argument\(\s*["']([^"']+)["']`),
	// sys.argv[n] references
	regexp.MustCompile(`sys\.argv\[(\d+)\]`),
}

var inputExtensions = map[string]bool{
	".csv": true, ".tsv": true, ".fasta": true, ".fa": true,
	".fastq": true, ".fq": true, ".bam": true, ".sam": true,
	".vcf": true, ".bed": true, ".gff": true, ".gtf": true,
	".json": true, ".txt": true, ".h5": true, ".hdf5": true,
}

var outputExtensions = map[string]bool{
	".csv": true, ".tsv": true, ".json": true, ".xlsx": true,
	".pkl": true, ".parquet": true, ".txt": true, ".html": true,
	".png": true, ".pdf": true, ".svg": true,
}

func scanScriptPaths(scriptPath string) []detectedPath {
	f, err := os.Open(scriptPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var paths []detectedPath
	seen := map[string]bool{}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		for _, re := range pathPatterns {
			matches := re.FindAllStringSubmatch(line, -1)
			for _, m := range matches {
				if len(m) < 2 {
					continue
				}
				p := m[1]
				if p == "" || p == "w" || p == "r" || p == "rb" || p == "wb" {
					continue
				}
				if seen[p] {
					continue
				}
				seen[p] = true

				kind := classifyPath(p)
				paths = append(paths, detectedPath{path: p, kind: kind})
			}
		}
	}
	return paths
}

func classifyPath(p string) string {
	ext := strings.ToLower(filepath.Ext(p))
	if outputExtensions[ext] {
		return "output"
	}
	if inputExtensions[ext] {
		return "input"
	}
	// Heuristic: paths with "output", "result", "save", "write" → output
	lower := strings.ToLower(p)
	if strings.Contains(lower, "output") || strings.Contains(lower, "result") ||
		strings.Contains(lower, "save") || strings.Contains(lower, "write") {
		return "output"
	}
	return "input"
}

// ─── Past run scanning ────────────────────────────────────────────────

func scanPastRuns(dir string) []pastRun {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var runs []pastRun
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		r := parseRunLog(filepath.Join(dir, e.Name()), e.Name())
		runs = append(runs, r)
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].time > runs[j].time
	})
	return runs
}

func parseRunLog(path, fileName string) pastRun {
	r := pastRun{fileName: fileName}
	f, err := os.Open(path)
	if err != nil {
		return r
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "script:") {
			r.script = strings.TrimSpace(strings.TrimPrefix(line, "script:"))
		} else if strings.HasPrefix(line, "started:") {
			r.time = strings.TrimSpace(strings.TrimPrefix(line, "started:"))
		} else if strings.HasPrefix(line, "status:") {
			status := strings.TrimSpace(strings.TrimPrefix(line, "status:"))
			if strings.HasPrefix(status, "OK") {
				r.status = "OK"
			} else {
				r.status = "FAIL"
			}
		}
	}
	return r
}

func readLogFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "Could not read log file."
	}
	return string(data)
}

// ─── Description parser ────────────────────────────────────────────────

func scanScriptsWithDescriptions(dir string) ([]scriptInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var scripts []scriptInfo
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".py") {
			desc := parseDescription(filepath.Join(dir, e.Name()))
			scripts = append(scripts, scriptInfo{name: e.Name(), description: desc})
		}
	}
	return scripts, nil
}

func parseDescription(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	inDocstring := false
	var docType string
	var lines []string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !inDocstring && len(lines) == 0 {
			if strings.HasPrefix(line, "#!") || line == "" {
				continue
			}
		}
		if !inDocstring && len(lines) == 0 {
			if strings.HasPrefix(line, `"""`) || strings.HasPrefix(line, `'''`) {
				docType = line[:3]
				rest := strings.TrimPrefix(line, docType)
				rest = strings.TrimSuffix(rest, docType)
				if rest != "" {
					return strings.TrimSpace(rest)
				}
				inDocstring = true
				continue
			}
		}
		if inDocstring {
			if idx := strings.Index(line, docType); idx >= 0 {
				prefix := strings.TrimSpace(line[:idx])
				if prefix != "" {
					lines = append(lines, prefix)
				}
				break
			}
			lines = append(lines, line)
			continue
		}
		if strings.HasPrefix(line, "#") && len(lines) == 0 {
			comment := strings.TrimPrefix(line, "#")
			comment = strings.TrimSpace(comment)
			if comment != "" {
				lines = append(lines, comment)
			}
			continue
		}
		break
	}
	if len(lines) > 0 {
		desc := strings.Join(lines, " ")
		for strings.Contains(desc, "  ") {
			desc = strings.ReplaceAll(desc, "  ", " ")
		}
		return strings.TrimSpace(desc)
	}
	return ""
}

// ─── Venv helper ───────────────────────────────────────────────────────

func venvPython(baseDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(baseDir, "venv", "Scripts", "python.exe")
	}
	return filepath.Join(baseDir, "venv", "bin", "python")
}

// ─── Setup wizard helpers ──────────────────────────────────────────────

func checkPython() (string, error) {
	for _, cmd := range []string{"python3", "python"} {
		out, err := exec.Command(cmd, "--version").CombinedOutput()
		if err == nil {
			version := strings.TrimSpace(string(out))
			return version, nil
		}
	}
	return "", fmt.Errorf("python not found in PATH")
}

func createVenv(pythonCmd, venvDir string) (string, error) {
	cmd := exec.Command(pythonCmd, "-m", "venv", venvDir)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func installPackages(pipPath string, packages []string) (string, error) {
	args := append([]string{"install", "--upgrade", "pip"}, packages...)
	cmd := exec.Command(pipPath, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func pipPath(venvDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venvDir, "Scripts", "pip.exe")
	}
	return filepath.Join(venvDir, "bin", "pip")
}

func checkVenvHealth(pythonPath string) (string, error) {
	cmd := exec.Command(pythonPath, "-c", "import sys; print(sys.version)")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func listInstalledPackages(pythonPath string) (string, error) {
	cmd := exec.Command(pythonPath, "-m", "pip", "list", "--format=columns")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// ─── Model ─────────────────────────────────────────────────────────────

type model struct {
	cfg          Config
	scripts      []scriptInfo
	pastRuns     []pastRun
	cursor       int
	chosen       string
	output       string
	logFile      string
	err          error
	spinner      spinner.Model
	viewport     viewport.Model
	quitting     bool
	width        int
	height       int
	ready        bool
	view         viewMode
	prevView     viewMode
	detected     []detectedPath
	setupStep    int
	setupPython  string
	setupVenv    string
	setupPkgs    string
	setupErr     string
	setupOutput  string
	inputs         []textinput.Model
	focusIdx       int
	healthPython   string
	healthPkgs     string
	healthErr      string
	pkgCursor      int
	pkgSelected    []bool
}

type scriptResult struct {
	output  string
	err     error
	logFile string
}

// ─── Main ──────────────────────────────────────────────────────────────

func main() {
	cfg := loadConfig()
	cfg.VenvPy = venvPython(".")

	// Auto-create directories
	os.MkdirAll(cfg.ScriptDir, 0755)
	os.MkdirAll(cfg.RunLogDir, 0755)
	os.MkdirAll(cfg.OutputDir, 0755)

	// Check if venv exists — if not, start setup wizard
	startView := modeIntro
	if _, err := os.Stat(cfg.VenvPy); err != nil {
		startView = modeSetup
	}

	f, err := os.OpenFile(cfg.LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err == nil {
		defer func() {
			if err := f.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "failed to close log file %s: %v\n", cfg.LogFile, err)
				log.Printf("failed to close log file %s: %v", cfg.LogFile, err)
			}
		}()
		log.SetOutput(f)
		log.Printf("--- pythro started at %s ---", time.Now().Format(time.RFC3339))
	}

	scripts, _ := scanScriptsWithDescriptions(cfg.ScriptDir)

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(custard)

	// Initialize package selection from config
	pkgSelected := make([]bool, len(availablePackages))
	for i, pkg := range availablePackages {
		for _, p := range cfg.Packages {
			if pkg.name == p {
				pkgSelected[i] = true
				break
			}
		}
	}

	ti := textinput.New()
	ti.Placeholder = cfg.ScriptDir
	ti.SetValue(cfg.ScriptDir)
	ti.CharLimit = 200
	ti.Width = 50

	m := model{
		cfg:         cfg,
		scripts:     scripts,
		spinner:     s,
		view:        startView,
		setupVenv:   ".",
		inputs:      []textinput.Model{ti},
		pkgSelected: pkgSelected,
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("TUI error: %v\n", err)
		os.Exit(1)
	}
}

// ─── TUI ───────────────────────────────────────────────────────────────

func (m model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, textinput.Blink)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if !m.ready {
			m.viewport = viewport.New(msg.Width, msg.Height-8)
			m.viewport.YPosition = 0
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = msg.Height - 8
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			m.quitting = true
			return m, tea.Quit

		case "q":
			switch m.view {
			case modeIntro, modeScripts, modeExplore:
				m.quitting = true
				return m, tea.Quit
			case modeOutput:
				m.view = modeScripts
				m.output = ""
				m.chosen = ""
				m.logFile = ""
				m.cursor = 0
			case modePastRun:
				m.view = modeExplore
				m.cursor = 0
			case modePreflight:
				m.view = modeScripts
				m.cursor = 0
			default:
				m.quitting = true
				return m, tea.Quit
			}

		case "enter", " ":
			switch m.view {
			case modeIntro:
				m.view = modeScripts

			case modeSetup:
				return m.handleSetupEnter(msg)

			case modeScripts:
				if len(m.scripts) > 0 && m.cursor < len(m.scripts) {
					m.chosen = m.scripts[m.cursor].name
					scriptPath := filepath.Join(m.cfg.ScriptDir, m.chosen)
					m.detected = scanScriptPaths(scriptPath)

					// Create output dir for this script
					scriptName := strings.TrimSuffix(m.chosen, ".py")
					outDir := filepath.Join(m.cfg.OutputDir, scriptName)
					os.MkdirAll(outDir, 0755)

					// Set output paths for detected outputs
					for i := range m.detected {
						if m.detected[i].kind == "output" {
							orig := m.detected[i].path
							base := filepath.Base(orig)
							m.detected[i].path = filepath.Join(outDir, base)
						}
					}

					if len(m.detected) > 0 {
						m.view = modePreflight
						return m, runHealthCheck(m.cfg)
					} else {
						m.view = modeRunning
						return m, runPythonScript(m.cfg, m.chosen, nil)
					}
				}

			case modePreflight:
				m.view = modeRunning
				return m, tea.Batch(runPythonScript(m.cfg, m.chosen, m.detected), runHealthCheck(m.cfg))

			case modeExplore:
				if len(m.pastRuns) > 0 && m.cursor < len(m.pastRuns) {
					m.prevView = modeExplore
					m.view = modePastRun
					logPath := filepath.Join(m.cfg.RunLogDir, m.pastRuns[m.cursor].fileName)
					m.output = readLogFile(logPath)
					m.logFile = logPath
					if m.ready {
						m.viewport.SetContent(m.output)
						m.viewport.GotoTop()
					}
				}

			case modePastRun:
				m.view = modeExplore
				m.cursor = 0
			}

		case "esc":
			switch m.view {
			case modeOutput, modePreflight:
				m.view = modeScripts
				m.output = ""
				m.chosen = ""
				m.logFile = ""
				m.detected = nil
				m.cursor = 0
			case modePastRun:
				m.view = modeExplore
				m.cursor = 0
			case modeExplore:
				m.view = modeScripts
				m.cursor = 0
			case modeInfo:
				m.view = modeScripts
			case modeSetup:
				m.view = modeScripts
				m.cursor = 0
				m.setupStep = 0
				m.setupErr = ""
				m.setupOutput = ""
			}

		case "e":
			if m.view == modeScripts {
				m.view = modeExplore
				m.pastRuns = scanPastRuns(m.cfg.RunLogDir)
				m.cursor = 0
			}

		case "s":
			if m.view == modeScripts {
				m.view = modeSetup
				m.setupStep = 0
				m.setupErr = ""
				m.setupOutput = ""

				// Initialize package selection from current config
				m.pkgSelected = make([]bool, len(availablePackages))
				for i, pkg := range availablePackages {
					for _, p := range m.cfg.Packages {
						if pkg.name == p {
							m.pkgSelected[i] = true
							break
						}
					}
				}
				m.pkgCursor = 0

				// Script dir input
				ti := textinput.New()
				ti.Placeholder = "./scripts"
				ti.SetValue(m.cfg.ScriptDir)
				ti.CharLimit = 200
				ti.Width = 50
				m.inputs = []textinput.Model{ti}
				m.focusIdx = 0
				return m, nil
			}

		case "i":
			if m.view == modeScripts || m.view == modeIntro {
				m.view = modeInfo
			} else if m.view == modeInfo {
				m.view = modeScripts
			}

		case "tab", "shift+tab":
			if m.view == modeSetup {
				if m.setupStep == 1 {
					// Tab from package selection to script dir
					m.setupStep = 2
					for i := range m.inputs {
						m.inputs[i].Focus()
					}
					return m, textinput.Blink
				} else if m.setupStep == 2 {
					// Tab from script dir back to package selection
					m.setupStep = 1
					for i := range m.inputs {
						m.inputs[i].Blur()
					}
					return m, nil
				}
			}

		case "up", "k":
			if m.view == modeSetup && m.setupStep == 1 {
				if m.pkgCursor > 0 {
					m.pkgCursor--
				}
			} else if m.cursor > 0 {
				m.cursor--
			}
			if m.view == modePastRun && m.ready {
				m.viewport.LineUp(1)
			}

		case "down", "j":
			switch m.view {
			case modeSetup:
				if m.setupStep == 1 {
					if m.pkgCursor < len(availablePackages)-1 {
						m.pkgCursor++
					}
				}
			case modeScripts:
				if m.cursor < len(m.scripts)-1 {
					m.cursor++
				}
			case modeExplore:
				if m.cursor < len(m.pastRuns)-1 {
					m.cursor++
				}
			case modePastRun:
				if m.ready {
					m.viewport.LineDown(1)
				}
			}
		}
	}

	// Update text inputs in setup mode
	if m.view == modeSetup && m.setupStep == 2 {
		cmds := make([]tea.Cmd, len(m.inputs))
		for i := range m.inputs {
			var cmd tea.Cmd
			m.inputs[i], cmd = m.inputs[i].Update(msg)
			cmds[i] = cmd
		}
		return m, tea.Batch(cmds...)
	}

	// Spinner tick
	if m.view == modeRunning {
		if _, ok := msg.(spinner.TickMsg); ok {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
	}

	// Setup done
	if _, ok := msg.(setupDoneMsg); ok {
		m.setupStep = 4
		m.cfg.VenvPy = venvPython(".")
		return m, nil
	}

	// Setup output
	if result, ok := msg.(setupOutputMsg); ok {
		m.setupOutput = result.output
		if result.err != nil {
			m.setupErr = result.err.Error()
			m.setupStep = 0
		} else {
			m.setupStep = 4
			m.cfg.VenvPy = venvPython(".")
		}
		return m, nil
	}

	// Script result
	if result, ok := msg.(scriptResult); ok {
		m.view = modeOutput
		m.output = result.output
		m.err = result.err
		m.logFile = result.logFile
		m.detected = nil
		if m.ready {
			m.viewport.SetContent(m.renderOutput())
			m.viewport.GotoTop()
		}
		return m, nil
	}

	// Health check result
	if hc, ok := msg.(healthCheckResult); ok {
		if hc.err != nil {
			m.healthErr = hc.err.Error()
		} else {
			m.healthPython = hc.python
			m.healthPkgs = hc.packages
		}
		return m, nil
	}

	return m, nil
}

// ─── Setup wizard logic ────────────────────────────────────────────────

func (m model) handleSetupEnter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.setupStep {
	case 0: // Confirm Python
		pyVer, err := checkPython()
		if err != nil {
			m.setupErr = err.Error()
			return m, nil
		}
		m.setupPython = pyVer
		m.setupStep = 1
		m.pkgCursor = 0
		return m, nil

	case 1: // Package selection - toggle checkbox
		if m.pkgCursor < len(m.pkgSelected) {
			m.pkgSelected[m.pkgCursor] = !m.pkgSelected[m.pkgCursor]
		}
		return m, nil

	case 2: // Script dir - confirm and install
		m.cfg.ScriptDir = m.inputs[0].Value()
		if m.cfg.ScriptDir == "" {
			m.cfg.ScriptDir = defaultConfig.ScriptDir
		}
		// Build selected packages list
		var pkgs []string
		for i, sel := range m.pkgSelected {
			if sel {
				pkgs = append(pkgs, availablePackages[i].name)
			}
		}
		if len(pkgs) == 0 {
			pkgs = []string{"pip"}
		}
		m.cfg.Packages = pkgs
		m.cfg.VenvPy = venvPython(".")
		m.setupStep = 3
		return m, m.doSetup()

	case 4: // Setup done
		// Save config
		m.cfg.OutputDir = defaultConfig.OutputDir
		m.cfg.RunLogDir = defaultConfig.RunLogDir
		m.cfg.LogFile = defaultConfig.LogFile
		m.cfg.MaxExecMinutes = defaultConfig.MaxExecMinutes
		_ = saveConfig(m.cfg)

		// Reload scripts
		m.scripts, _ = scanScriptsWithDescriptions(m.cfg.ScriptDir)
		m.view = modeScripts
		m.cursor = 0
		return m, nil
	}
	return m, nil
}

type setupOutputMsg struct {
	output string
	err    error
}

type healthCheckResult struct {
	python   string
	packages string
	err      error
}

func runHealthCheck(cfg Config) tea.Cmd {
	return func() tea.Msg {
		python, err := checkVenvHealth(cfg.VenvPy)
		if err != nil {
			return healthCheckResult{err: err}
		}
		pkgs, _ := listInstalledPackages(cfg.VenvPy)
		return healthCheckResult{python: python, packages: pkgs}
	}
}

func (m model) doSetup() tea.Cmd {
	return func() tea.Msg {
		venvDir := "."
		pythonCmd := "python3"
		var output string

		// Create venv
		out, err := createVenv(pythonCmd, venvDir)
		output += out
		if err != nil {
			return setupOutputMsg{output: output, err: fmt.Errorf("venv creation failed: %w", err)}
		}

		// Install packages
		out, err = installPackages(pipPath(venvDir), m.cfg.Packages)
		output += out
		if err != nil {
			return setupOutputMsg{output: output, err: fmt.Errorf("package install failed: %w", err)}
		}

		return setupOutputMsg{output: output}
	}
}

type setupDoneMsg struct{}

// ─── Script execution ─────────────────────────────────────────────────

func runPythonScript(cfg Config, script string, detected []detectedPath) tea.Cmd {
	return func() tea.Msg {
		scriptPath := filepath.Clean(filepath.Join(cfg.ScriptDir, script))
		if !strings.HasPrefix(scriptPath, filepath.Clean(cfg.ScriptDir)+string(os.PathSeparator)) &&
			scriptPath != filepath.Clean(cfg.ScriptDir) {
			return scriptResult{err: fmt.Errorf("path traversal blocked: %s", script)}
		}

		timestamp := time.Now().Format("20060102_150405")
		logName := fmt.Sprintf("%s_%s.log", strings.TrimSuffix(script, ".py"), timestamp)
		logPath := filepath.Join(cfg.RunLogDir, logName)

		logFile, err := os.Create(logPath)
		if err != nil {
			return scriptResult{err: fmt.Errorf("cannot create run log: %w", err)}
		}
		defer logFile.Close()

		fmt.Fprintf(logFile, "script:  %s\n", script)
		fmt.Fprintf(logFile, "env:     %s\n", cfg.VenvPy)
		fmt.Fprintf(logFile, "started: %s\n", time.Now().Format(time.RFC3339))
		fmt.Fprintf(logFile, "packages: %s\n", strings.Join(cfg.Packages, ", "))
		fmt.Fprintf(logFile, "%s\n\n", strings.Repeat("─", 50))

		log.Printf("EXEC: %s via %s", scriptPath, cfg.VenvPy)

		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.MaxExecMinutes)*time.Minute)
		defer cancel()

		cmd := exec.CommandContext(ctx, cfg.VenvPy, scriptPath)

		// Inject PYTHRO_OUTPUT_DIR env var
		cmd.Env = append(os.Environ(),
			fmt.Sprintf("PYTHRO_OUTPUT_DIR=%s", filepath.Join(cfg.OutputDir, strings.TrimSuffix(script, ".py"))),
			fmt.Sprintf("PYTHRO_SCRIPT_DIR=%s", cfg.ScriptDir),
		)

		stdoutPipe, err := cmd.StdoutPipe()
		if err != nil {
			return scriptResult{err: fmt.Errorf("stdout pipe: %w", err)}
		}
		stderrPipe, err := cmd.StderrPipe()
		if err != nil {
			return scriptResult{err: fmt.Errorf("stderr pipe: %w", err)}
		}
		if err := cmd.Start(); err != nil {
			return scriptResult{err: fmt.Errorf("start failed: %w", err)}
		}

		outBytes, _ := io.ReadAll(stdoutPipe)
		errBytes, _ := io.ReadAll(stderrPipe)
		waitErr := cmd.Wait()

		combined := string(outBytes)
		if len(errBytes) > 0 {
			if combined != "" {
				combined += "\n"
			}
			combined += string(errBytes)
		}

		fmt.Fprintf(logFile, "%s\n", combined)
		fmt.Fprintf(logFile, "\n%s\n", strings.Repeat("─", 50))
		if waitErr != nil {
			fmt.Fprintf(logFile, "status:  FAILED — %v\n", waitErr)
		} else {
			fmt.Fprintf(logFile, "status:  OK\n")
		}
		fmt.Fprintf(logFile, "ended:   %s\n", time.Now().Format(time.RFC3339))

		if waitErr != nil {
			return scriptResult{err: fmt.Errorf("exit error: %w", waitErr), output: combined, logFile: logPath}
		}
		return scriptResult{output: combined, logFile: logPath}
	}
}

// ─── Output helpers ────────────────────────────────────────────────────

func (m model) renderOutput() string {
	var sb strings.Builder
	if m.err != nil {
		sb.WriteString(errorStyle.Render("ERROR") + "\n\n")
		sb.WriteString(errorStyle.Render(m.err.Error()) + "\n\n")
	}
	if m.output != "" {
		sb.WriteString(m.output)
	}
	return sb.String()
}

func hyperLink(path, label string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return label
	}
	return fmt.Sprintf("\033]8;;file://%s\033\\%s\033]8;;\033\\", abs, label)
}

// ─── Brand tag helper ─────────────────────────────────────────────────

func brandTag() string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(dark).
		Background(custard).
		Padding(0, 1).
		Render("pythro")
}

// ─── View ──────────────────────────────────────────────────────────────

func (m model) View() string {
	if m.quitting {
		return "\n"
	}

	var sb strings.Builder

	switch m.view {

	// ── Splash ──
	case modeIntro:
		sb.WriteString("\n")
		sb.WriteString(custardBold.Render(logo) + "\n\n")
		sb.WriteString(fmt.Sprintf("  %s  %s\n\n", brandTag(), dimStyle.Render("v0.1")))
		sb.WriteString(fmt.Sprintf("  %s\n\n", dimStyle.Render("python runner for biologists")))
		sb.WriteString(divider + "\n\n")
		sb.WriteString("  welcome to pythro.\n\n")
		sb.WriteString("  run python scripts safely in a sandboxed\n")
		sb.WriteString("  environment — no setup needed.\n\n")
		sb.WriteString(divider + "\n\n")
		sb.WriteString(fmt.Sprintf("  env:     %s\n", normalStyle.Render(m.cfg.VenvPy)))
		sb.WriteString(fmt.Sprintf("  scripts: %s\n", normalStyle.Render(fmt.Sprintf("%d found", len(m.scripts)))))
		sb.WriteString(fmt.Sprintf("  log:     %s\n", normalStyle.Render(m.cfg.RunLogDir)))
		sb.WriteString("\n" + hintStyle.Render("  press any key to start") + "\n")
		return sb.String()

	// ── Setup wizard ──
	case modeSetup:
		sb.WriteString("\n")
		sb.WriteString(custardBold.Render(logo) + "\n")
		sb.WriteString(fmt.Sprintf("  %s  %s\n\n", brandTag(), dimStyle.Render("first-time setup")))
		sb.WriteString(divider + "\n\n")

		switch m.setupStep {
		case 0: // Python check
			sb.WriteString("  step 1: checking python installation\n\n")
			if m.setupErr != "" {
				sb.WriteString(fmt.Sprintf("  %s %s\n\n", errorStyle.Render("✗"), m.setupErr))
				sb.WriteString("  install python 3.9+ and try again.\n")
				sb.WriteString("  https://www.python.org/downloads/\n")
			} else {
				sb.WriteString(fmt.Sprintf("  %s python found: %s\n\n", okStyle.Render("✓"), normalStyle.Render(m.setupPython)))
				sb.WriteString("  " + hintStyle.Render("[enter: continue]  [esc: back]") + "\n")
			}

		case 1: // Package selection
			sb.WriteString("  step 2: select packages\n\n")
			for i, pkg := range availablePackages {
				cursor := " "
				if i == m.pkgCursor {
					cursor = custardBold.Render("▸")
				}
				box := "[ ]"
				if m.pkgSelected[i] {
					box = okStyle.Render("[x]")
				}
				sb.WriteString(fmt.Sprintf("  %s %s %s  %s\n", cursor, box, normalStyle.Render(pkg.name), dimStyle.Render(pkg.desc)))
			}
			sb.WriteString("\n  " + hintStyle.Render("[↑/↓: navigate]  [enter: toggle]  [tab: next]") + "\n")

		case 2: // Script dir
			sb.WriteString("  step 3: script directory\n\n")
			sb.WriteString("  " + dimStyle.Render("where to find your .py scripts:") + "\n")
			sb.WriteString("  " + m.inputs[0].View() + "\n\n")
			sb.WriteString("  " + hintStyle.Render("[tab: back]  [enter: install]") + "\n")

		case 3: // Installing
			sb.WriteString("  step 4: installing packages\n\n")
			if m.setupOutput != "" {
				sb.WriteString("  ┌─── install output ───────────────────────────┐\n")
				lines := strings.Split(m.setupOutput, "\n")
				for _, line := range lines {
					if line == "" {
						continue
					}
					if len(line) > 44 {
						line = line[:41] + "..."
					}
					sb.WriteString(fmt.Sprintf("  │ %s\n", normalStyle.Render(line)))
				}
				sb.WriteString("  └─────────────────────────────────────────────┘\n\n")
			} else {
				sb.WriteString(fmt.Sprintf("  %s creating virtual environment...\n", m.spinner.View()))
				sb.WriteString(fmt.Sprintf("  %s installing %s\n", m.spinner.View(), normalStyle.Render(strings.Join(m.cfg.Packages, ", "))))
				sb.WriteString("\n  " + hintStyle.Render("this may take a minute...") + "\n")
			}
			return sb.String()

		case 4: // Done
			sb.WriteString(fmt.Sprintf("  %s setup complete!\n\n", okStyle.Render("✓")))
			sb.WriteString(fmt.Sprintf("  installed: %s\n", normalStyle.Render(strings.Join(m.cfg.Packages, ", "))))
			sb.WriteString(fmt.Sprintf("  scripts:   %s\n\n", normalStyle.Render(m.cfg.ScriptDir)))
			sb.WriteString("  pythro is ready to use.\n\n")
			sb.WriteString("  " + hintStyle.Render("[enter: continue]") + "\n")
		}
		return sb.String()

	// ── Running ──
	case modeRunning:
		sb.WriteString(brandTag() + "\n")
		sb.WriteString(divider + "\n\n")
		sb.WriteString(fmt.Sprintf("  %s Running %s ...\n",
			m.spinner.View(), selectedStyle.Render(m.chosen)))
		sb.WriteString("\n" + hintStyle.Render("  press 'q' to force quit") + "\n")
		return sb.String()

	// ── Preflight ──
	case modePreflight:
		sb.WriteString(brandTag() + " ")
		sb.WriteString(dimStyle.Render("pre-flight check") + "\n")
		sb.WriteString(divider + "\n\n")
		sb.WriteString(custardBold.Render(fmt.Sprintf("  %s", m.chosen)) + "\n\n")

		sb.WriteString("  venv health:\n")
		if m.healthErr != "" {
			sb.WriteString(fmt.Sprintf("    %s %s\n", errorStyle.Render("✗"), m.healthErr))
		} else if m.healthPython != "" {
			sb.WriteString(fmt.Sprintf("    %s python: %s\n", okStyle.Render("✓"), normalStyle.Render(m.healthPython)))
			if m.healthPkgs != "" {
				pkgLines := strings.Split(m.healthPkgs, "\n")
				if len(pkgLines) > 3 {
					sb.WriteString(fmt.Sprintf("    %s packages: %s (+%d more)\n", okStyle.Render("✓"), normalStyle.Render(strings.Join(pkgLines[1:3], ", ")), len(pkgLines)-3))
				} else if len(pkgLines) > 1 {
					sb.WriteString(fmt.Sprintf("    %s packages: %s\n", okStyle.Render("✓"), normalStyle.Render(strings.Join(pkgLines[1:], ", "))))
				}
			}
		}
		sb.WriteString("\n")

		sb.WriteString("  detected file references:\n\n")
		for _, dp := range m.detected {
			icon := "→"
			style := normalStyle
			if dp.kind == "output" {
				icon = "←"
				style = custardBold
			}
			sb.WriteString(fmt.Sprintf("    %s %s %s\n", dimStyle.Render(icon), style.Render(dp.kind), normalStyle.Render(dp.path)))
		}

		sb.WriteString(fmt.Sprintf("\n  output dir: %s\n", normalStyle.Render(filepath.Join(m.cfg.OutputDir, strings.TrimSuffix(m.chosen, ".py")))))
		sb.WriteString(fmt.Sprintf("  env var:    %s\n", normalStyle.Render("PYTHRO_OUTPUT_DIR")))
		sb.WriteString("\n" + hintStyle.Render("[enter: run]  [esc: cancel]") + "\n")
		return sb.String()

	// ── Output ──
	case modeOutput:
		sb.WriteString(brandTag() + " ")
		sb.WriteString(dimStyle.Render("result") + "\n")
		sb.WriteString(divider + "\n\n")
		sb.WriteString(custardBold.Render(fmt.Sprintf("  %s", m.chosen)) + "\n\n")
		if m.logFile != "" {
			sb.WriteString(fmt.Sprintf("  log: %s\n\n", dimStyle.Render(hyperLink(m.logFile, m.logFile))))
		}
		if m.err != nil {
			sb.WriteString(errorStyle.Render("  ERROR") + "\n")
			sb.WriteString(fmt.Sprintf("  %s\n\n", errorStyle.Render(m.err.Error())))
		}
		if m.ready {
			m.viewport.SetContent(m.output)
			sb.WriteString(m.viewport.View())
		} else if m.output != "" {
			sb.WriteString(m.output)
		}
		sb.WriteString("\n" + hintStyle.Render("[↑/↓: scroll]  [esc: back]  [q: quit]") + "\n")
		return sb.String()

	// ── Past run viewer ──
	case modePastRun:
		sb.WriteString(brandTag() + " ")
		sb.WriteString(dimStyle.Render("past run") + "\n")
		sb.WriteString(divider + "\n\n")
		if m.cursor < len(m.pastRuns) {
			r := m.pastRuns[m.cursor]
			statusSt := okStyle.Render(r.status)
			if r.status != "OK" {
				statusSt = errorStyle.Render(r.status)
			}
			sb.WriteString(fmt.Sprintf("  script: %s\n", custardBold.Render(r.script)))
			sb.WriteString(fmt.Sprintf("  time:   %s\n", normalStyle.Render(r.time)))
			sb.WriteString(fmt.Sprintf("  status: %s\n\n", statusSt))
			if m.logFile != "" {
				sb.WriteString(fmt.Sprintf("  log: %s\n\n", dimStyle.Render(hyperLink(m.logFile, m.logFile))))
			}
		}
		if m.ready {
			m.viewport.SetContent(m.output)
			sb.WriteString(m.viewport.View())
		} else if m.output != "" {
			sb.WriteString(m.output)
		}
		sb.WriteString("\n" + hintStyle.Render("[↑/↓: scroll]  [enter/esc: back]  [q: quit]") + "\n")
		return sb.String()

	// ── Explore past runs ──
	case modeExplore:
		sb.WriteString(brandTag() + " ")
		sb.WriteString(dimStyle.Render("past runs") + "\n")
		sb.WriteString(divider + "\n\n")
		if len(m.pastRuns) == 0 {
			sb.WriteString("  no past runs found.\n\n")
			sb.WriteString("  run a script first, then come back here.\n")
		} else {
			for i, r := range m.pastRuns {
				prefix := "  "
				nameStyle := normalStyle
				if m.cursor == i {
					prefix = custardBold.Render("▸ ")
					nameStyle = selectedStyle
				}
				statusSt := okStyle.Render(r.status)
				if r.status != "OK" {
					statusSt = errorStyle.Render(r.status)
				}
				sb.WriteString(fmt.Sprintf("%s%s  %s  %s\n",
					prefix, nameStyle.Render(r.script), statusSt, dimStyle.Render(r.time)))
			}
		}
		sb.WriteString("\n" + hintStyle.Render("[↑/↓: select]  [enter: view log]  [esc: back]  [q: quit]") + "\n")
		return sb.String()

	// ── Info / Help ──
	case modeInfo:
		sb.WriteString("\n")
		sb.WriteString(custardBold.Render(logo) + "\n")
		sb.WriteString(fmt.Sprintf("  %s  %s\n\n", brandTag(), dimStyle.Render("v0.1")))
		sb.WriteString(divider + "\n\n")
		sb.WriteString(custardBold.Render("  keyboard shortcuts") + "\n\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[↑/↓]"), dimStyle.Render("navigate scripts")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[enter]"), dimStyle.Render("select / run / confirm")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[e]"), dimStyle.Render("browse past runs")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[s]"), dimStyle.Render("re-run setup wizard")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[i]"), dimStyle.Render("show / hide this screen")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[tab]"), dimStyle.Render("switch field (setup wizard)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", normalStyle.Render("[esc]"), dimStyle.Render("go back")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n\n", normalStyle.Render("[q]"), dimStyle.Render("quit")))
		sb.WriteString(divider + "\n\n")
		sb.WriteString(custardBold.Render("  about") + "\n\n")
		sb.WriteString(fmt.Sprintf("  %s\n", normalStyle.Render("pythro runs python scripts in a sandboxed")))
		sb.WriteString(fmt.Sprintf("  %s\n", normalStyle.Render("venv — never touching system python.")))
		sb.WriteString(fmt.Sprintf("  %s\n\n", normalStyle.Render("built for biologists who aren't data scientists.")))
		sb.WriteString(fmt.Sprintf("  %s\n", dimStyle.Render("github.com/embr-labs/pythro")))
		sb.WriteString("\n" + hintStyle.Render("  press [i] for info  •  any key to start") + "\n")
		return sb.String()

	// ── Script list ──
	case modeScripts:
		sb.WriteString(brandTag() + " ")
		sb.WriteString(dimStyle.Render("python runner for biologists") + "\n")
		sb.WriteString(divider + "\n\n")
		sb.WriteString(custardBold.Render("  choose a script:") + "\n\n")
		for i, s := range m.scripts {
			prefix := "  "
			nameStyle := normalStyle
			if m.cursor == i {
				prefix = custardBold.Render("▸ ")
				nameStyle = selectedStyle
			}
			sb.WriteString(fmt.Sprintf("%s%s\n", prefix, nameStyle.Render(s.name)))
			if s.description != "" {
				sb.WriteString(fmt.Sprintf("    %s\n", descStyle.Render(s.description)))
			}
		}
		sb.WriteString("\n" + hintStyle.Render("[↑/↓: navigate]  [enter: run]  [e: past runs]  [s: setup]  [i: info]  [q: quit]") + "\n")
		return sb.String()
	}

	return sb.String()
}
