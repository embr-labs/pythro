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
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ─── Config ────────────────────────────────────────────────────────────

type Config struct {
	ScriptDir      string
	VenvPy         string
	LogFile        string
	RunLogDir      string
	MaxExecMinutes int
}

// ─── Colors — custard, cream & pie crust ───────────────────────────────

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
	custardBold = lipgloss.NewStyle().Foreground(custard).Bold(true)
	creamBold   = lipgloss.NewStyle().Foreground(cream).Bold(true)
	goldenBold  = lipgloss.NewStyle().Foreground(golden).Bold(true)
	selectedStyle = lipgloss.NewStyle().Foreground(custard).Bold(true)
	normalStyle = lipgloss.NewStyle().Foreground(cream)
	descStyle   = lipgloss.NewStyle().Foreground(dim)
	errorStyle  = lipgloss.NewStyle().Foreground(errRed).Bold(true)
	okStyle     = lipgloss.NewStyle().Foreground(greenOk).Bold(true)
	dimStyle    = lipgloss.NewStyle().Foreground(dim).Italic(true)
	hintStyle   = lipgloss.NewStyle().Foreground(dim)
	divider     = lipgloss.NewStyle().Foreground(pieCrust).Render(strings.Repeat("─", 56))
)

// ─── Font-art logo ─────────────────────────────────────────────────────

var logo = `
 ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄ ▄▀▄
 ▀▄█ █▀█ █▀█ █▀▄ █▀█ ▀▄█
  ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀ ▀  ▀`

var pieIcon = `
    .-""""-.
   /  cream \
  |  .-"""-. |
  | | ▄▀▄ | |
   \ '.___.' /
    '-----'`

// ─── View modes ────────────────────────────────────────────────────────

type viewMode int

const (
	modeIntro viewMode = iota
	modeScripts
	modeRunning
	modeOutput
	modeExplore
	modePastRun
)

// ─── Script info ──────────────────────────────────────────────────────

type scriptInfo struct {
	name        string
	description string
}

// ─── Past run info ─────────────────────────────────────────────────────

type pastRun struct {
	fileName string
	script   string
	status   string
	time     string
	duration string
}

// ─── Venv helper ───────────────────────────────────────────────────────

func venvPython(baseDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(baseDir, "venv", "Scripts", "python.exe")
	}
	return filepath.Join(baseDir, "venv", "bin", "python")
}

// ─── Model ─────────────────────────────────────────────────────────────

type model struct {
	cfg        Config
	scripts    []scriptInfo
	pastRuns   []pastRun
	cursor     int
	chosen     string
	output     string
	logFile    string
	err        error
	spinner    spinner.Model
	viewport   viewport.Model
	quitting   bool
	width      int
	height     int
	ready      bool
	view       viewMode
	prevView   viewMode
}

type scriptResult struct {
	output  string
	err     error
	logFile string
}

// ─── Main ──────────────────────────────────────────────────────────────

func main() {
	selfPath, _ := os.Executable()
	selfDir := filepath.Dir(selfPath)

	cfg := Config{
		ScriptDir:      filepath.Join(selfDir, "scripts"),
		VenvPy:         venvPython(selfDir),
		LogFile:        filepath.Join(selfDir, "runner_audit.log"),
		RunLogDir:      filepath.Join(selfDir, "logs"),
		MaxExecMinutes: 10,
	}

	if err := verifyEnvironment(cfg); err != nil {
		fmt.Printf("Environment init failed:\n%v\n", err)
		os.Exit(1)
	}

	f, err := os.OpenFile(cfg.LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("Failed to open log file: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()
	log.SetOutput(f)
	log.Printf("--- pythro started at %s ---", time.Now().Format(time.RFC3339))

	scripts, err := scanScriptsWithDescriptions(cfg.ScriptDir)
	if err != nil {
		fmt.Printf("Failed to scan scripts: %v\n", err)
		os.Exit(1)
	}

	if len(scripts) == 0 {
		fmt.Printf("No .py scripts found in '%s'. Add scripts and re-run.\n", cfg.ScriptDir)
		os.Exit(0)
	}

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(custard)

	m := model{
		cfg:     cfg,
		scripts: scripts,
		spinner: s,
		view:    modeIntro,
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("TUI error: %v\n", err)
		os.Exit(1)
	}
}

// ─── Environment checks ───────────────────────────────────────────────

func verifyEnvironment(cfg Config) error {
	if err := os.MkdirAll(cfg.ScriptDir, 0755); err != nil {
		return fmt.Errorf("cannot create script dir: %w", err)
	}
	if err := os.MkdirAll(cfg.RunLogDir, 0755); err != nil {
		return fmt.Errorf("cannot create log dir: %w", err)
	}
	info, err := os.Stat(cfg.VenvPy)
	if err != nil {
		return fmt.Errorf("python venv not found at %s — run setup first", cfg.VenvPy)
	}
	if info.Mode()&0111 == 0 {
		return fmt.Errorf("python binary at %s is not executable", cfg.VenvPy)
	}
	return nil
}

// ─── Script scanning + description parsing ────────────────────────────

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

// ─── Script execution ─────────────────────────────────────────────────

func runPythonScript(cfg Config, script string) tea.Cmd {
	return func() tea.Msg {
		scriptPath := filepath.Clean(filepath.Join(cfg.ScriptDir, script))
		if !strings.HasPrefix(scriptPath, filepath.Clean(cfg.ScriptDir)+string(os.PathSeparator)) &&
			scriptPath != filepath.Clean(cfg.ScriptDir) {
			err := fmt.Errorf("path traversal blocked: %s", script)
			log.Printf("SECURITY: %v", err)
			return scriptResult{err: err}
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
		fmt.Fprintf(logFile, "%s\n\n", strings.Repeat("─", 50))

		log.Printf("EXEC: %s via %s", scriptPath, cfg.VenvPy)

		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.MaxExecMinutes)*time.Minute)
		defer cancel()

		cmd := exec.CommandContext(ctx, cfg.VenvPy, scriptPath)
		stdoutPipe, err := cmd.StdoutPipe()
		if err != nil {
			return scriptResult{err: fmt.Errorf("stdout pipe: %w", err)}
		}
		stderrPipe, err := cmd.StderrPipe()
		if err != nil {
			return scriptResult{err: fmt.Errorf("stderr pipe: %w", err)}
		}
		if err := cmd.Start(); err != nil {
			log.Printf("ERROR starting %s: %v", script, err)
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
			log.Printf("FAIL: %s — %v", script, waitErr)
			return scriptResult{err: fmt.Errorf("exit error: %w", waitErr), output: combined, logFile: logPath}
		}

		log.Printf("OK: %s completed", script)
		return scriptResult{output: combined, logFile: logPath}
	}
}

// ─── TUI ───────────────────────────────────────────────────────────────

func (m model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if !m.ready {
			m.viewport = viewport.New(msg.Width, msg.Height-6)
			m.viewport.YPosition = 0
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = msg.Height - 6
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			m.quitting = true
			return m, tea.Quit

		case "q":
			switch m.view {
			case modeIntro:
				m.quitting = true
				return m, tea.Quit
			case modeScripts, modeExplore:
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
			default:
				m.quitting = true
				return m, tea.Quit
			}

		case "enter", " ":
			switch m.view {
			case modeIntro:
				m.view = modeScripts
			case modeScripts:
				if m.cursor < len(m.scripts) {
					m.view = modeRunning
					m.chosen = m.scripts[m.cursor].name
					m.output = ""
					m.err = nil
					return m, runPythonScript(m.cfg, m.chosen)
				}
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
			case modeOutput:
				m.view = modeScripts
				m.output = ""
				m.chosen = ""
				m.logFile = ""
				m.cursor = 0
			case modePastRun:
				m.view = modeExplore
				m.cursor = 0
			case modeExplore:
				m.view = modeScripts
				m.cursor = 0
			}

		case "e":
			if m.view == modeScripts {
				m.view = modeExplore
				m.pastRuns = scanPastRuns(m.cfg.RunLogDir)
				m.cursor = 0
			}

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
			if m.view == modePastRun && m.ready {
				m.viewport.LineUp(1)
			}

		case "down", "j":
			switch m.view {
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

	case spinner.TickMsg:
		if m.view == modeRunning {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}

	case scriptResult:
		m.view = modeOutput
		m.output = msg.output
		m.err = msg.err
		m.logFile = msg.logFile
		if m.ready {
			m.viewport.SetContent(m.renderOutput())
			m.viewport.GotoTop()
		}
		return m, nil
	}

	return m, nil
}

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

// ─── Hyperlinks (OSC 8) ───────────────────────────────────────────────

func hyperLink(path, label string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return label
	}
	return fmt.Sprintf("\033]8;;file://%s\033\\%s\033]8;;\033\\", abs, label)
}

// ─── View ──────────────────────────────────────────────────────────────

func (m model) View() string {
	if m.quitting {
		return "\n"
	}

	var sb strings.Builder

	brandTag := func() string {
		return lipgloss.NewStyle().
			Bold(true).
			Foreground(dark).
			Background(custard).
			Padding(0, 1).
			Render("pythro")
	}

	switch m.view {

	// ── Splash ──
	case modeIntro:
		sb.WriteString("\n")
		sb.WriteString(custardBold.Render(logo) + "\n")
		sb.WriteString(goldenBold.Render(pieIcon) + "\n\n")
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

	// ── Running ──
	case modeRunning:
		sb.WriteString(brandTag() + "\n")
		sb.WriteString(divider + "\n\n")
		sb.WriteString(fmt.Sprintf("  %s Running %s ...\n",
			m.spinner.View(), selectedStyle.Render(m.chosen)))
		sb.WriteString("\n" + hintStyle.Render("  press 'q' to force quit") + "\n")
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
					prefix,
					nameStyle.Render(r.script),
					statusSt,
					dimStyle.Render(r.time),
				))
			}
		}
		sb.WriteString("\n" + hintStyle.Render("[↑/↓: select]  [enter: view log]  [esc: back]  [q: quit]") + "\n")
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
		sb.WriteString("\n" + hintStyle.Render("[↑/↓: navigate]  [enter: run]  [e: explore past runs]  [q: quit]") + "\n")
		return sb.String()
	}

	return sb.String()
}
