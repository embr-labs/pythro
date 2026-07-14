package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	MaxExecMinutes int
}

// ─── Colors ────────────────────────────────────────────────────────────

var (
	green  = lipgloss.Color("#33E666")
	purple = lipgloss.Color("#9933FF")
	white  = lipgloss.Color("#FAFAFA")
	dim    = lipgloss.Color("#666666")
	dark   = lipgloss.Color("#1A1A2E")
	errRed = lipgloss.Color("#FF4444")
)

// ─── Styles ────────────────────────────────────────────────────────────

var (
	brandStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(purple).
			Padding(0, 1)

	greenBold = lipgloss.NewStyle().
			Foreground(green).
			Bold(true)

	purpleBold = lipgloss.NewStyle().
			Foreground(purple).
			Bold(true)

	selectedStyle = lipgloss.NewStyle().
			Foreground(green).
			Bold(true)

	normalStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#A0A0A0"))

	errorStyle = lipgloss.NewStyle().
			Foreground(errRed).
			Bold(true)

	successStyle = lipgloss.NewStyle().
			Foreground(green)

	dimStyle = lipgloss.NewStyle().
			Foreground(dim).
			Italic(true)

	hintStyle = lipgloss.NewStyle().
			Foreground(dim)

	divider = lipgloss.NewStyle().
		Foreground(purple).
		Render(strings.Repeat("─", 60))
)

// ─── Model ─────────────────────────────────────────────────────────────

type model struct {
	cfg       Config
	scripts   []string
	cursor    int
	chosen    string
	output    string
	running   bool
	err       error
	spinner   spinner.Model
	viewport  viewport.Model
	quitting  bool
	width     int
	height    int
	ready     bool
	showIntro bool
}

type scriptResult struct {
	output string
	err    error
}

// ─── Branding ──────────────────────────────────────────────────────────

const (
	brandName    = "PYTHRO"
	brandTagline = "python runner for biologists"
	version      = "v0.1"
)

var logo = `
  ██████╗ ██╗   ██╗████████╗███████╗██████╗ ███╗   ███╗
  ██╔══██╗╚██╗ ██╔╝╚══██╔══╝██╔════╝██╔══██╗████╗ ████║
  ██████╔╝ ╚████╔╝    ██║   █████╗  ██████╔╝██╔████╔██║
  ██╔═══╝   ╚██╔╝     ██║   ██╔══╝  ██╔══██╗██║╚██╔╝██║
  ██║        ██║      ██║   ███████╗██║  ██║██║ ╚═╝ ██║
  ╚═╝        ╚═╝      ╚═╝   ╚══════╝╚═╝  ╚═╝╚═╝     ╚═╝`

// ─── Venv helper ───────────────────────────────────────────────────────

func venvPython(baseDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(baseDir, "venv", "Scripts", "python.exe")
	}
	return filepath.Join(baseDir, "venv", "bin", "python")
}

// ─── Main ──────────────────────────────────────────────────────────────

func main() {
	selfPath, _ := os.Executable()
	selfDir := filepath.Dir(selfPath)

	cfg := Config{
		ScriptDir:      filepath.Join(selfDir, "scripts"),
		VenvPy:         venvPython(selfDir),
		LogFile:        filepath.Join(selfDir, "runner_audit.log"),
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
	log.Printf("--- %s started at %s ---", brandName, time.Now().Format(time.RFC3339))

	scripts, err := scanScripts(cfg.ScriptDir)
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
	s.Style = lipgloss.NewStyle().Foreground(green)

	m := model{
		cfg:       cfg,
		scripts:   scripts,
		spinner:   s,
		showIntro: true,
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

	info, err := os.Stat(cfg.VenvPy)
	if err != nil {
		return fmt.Errorf("python venv not found at %s — run setup first", cfg.VenvPy)
	}

	if info.Mode()&0111 == 0 {
		return fmt.Errorf("python binary at %s is not executable", cfg.VenvPy)
	}

	return nil
}

func scanScripts(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var scripts []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".py") {
			scripts = append(scripts, e.Name())
		}
	}
	return scripts, nil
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

		if waitErr != nil {
			log.Printf("FAIL: %s — %v", script, waitErr)
			return scriptResult{err: fmt.Errorf("exit error: %w", waitErr), output: combined}
		}

		log.Printf("OK: %s completed", script)
		return scriptResult{output: combined}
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
		// Dismiss intro with any key
		if m.showIntro {
			switch msg.String() {
			case "ctrl+c":
				m.quitting = true
				return m, tea.Quit
			default:
				m.showIntro = false
			}
			return m, nil
		}

		switch msg.String() {
		case "ctrl+c", "q":
			if !m.running {
				m.quitting = true
				return m, tea.Quit
			}
		case "up", "k":
			if !m.running && m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if !m.running && m.cursor < len(m.scripts)-1 {
				m.cursor++
			}
		case "enter":
			if !m.running {
				m.running = true
				m.err = nil
				m.output = ""
				m.chosen = m.scripts[m.cursor]
				return m, runPythonScript(m.cfg, m.chosen)
			}
		case "esc":
			if !m.running && m.output != "" {
				m.output = ""
				m.chosen = ""
			}
		}

	case spinner.TickMsg:
		if m.running {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}

	case scriptResult:
		m.running = false
		m.output = msg.output
		m.err = msg.err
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

// ─── View ──────────────────────────────────────────────────────────────

func (m model) View() string {
	if m.quitting {
		return "\n"
	}

	var sb strings.Builder

	// Intro / splash screen
	if m.showIntro {
		sb.WriteString("\n")
		sb.WriteString(greenBold.Render(logo) + "\n\n")

		brandLine := lipgloss.NewStyle().
			Bold(true).
			Foreground(purple).
			Render(brandName)

		sb.WriteString(fmt.Sprintf("  %s  %s\n\n", brandLine, dimStyle.Render(version)))
		sb.WriteString(fmt.Sprintf("  %s\n\n", dimStyle.Render(brandTagline)))
		sb.WriteString(divider + "\n\n")
		sb.WriteString(fmt.Sprintf("  env:     %s\n", normalStyle.Render(m.cfg.VenvPy)))
		sb.WriteString(fmt.Sprintf("  scripts: %s\n", normalStyle.Render(fmt.Sprintf("%d found", len(m.scripts)))))
		sb.WriteString(fmt.Sprintf("  log:     %s\n", normalStyle.Render(m.cfg.LogFile)))
		sb.WriteString("\n" + hintStyle.Render("  press any key to continue") + "\n")
		return sb.String()
	}

	// Header
	sb.WriteString(brandStyle.Render(fmt.Sprintf(" %s ", brandName)) + " ")
	sb.WriteString(dimStyle.Render(brandTagline) + "\n")
	sb.WriteString(divider + "\n\n")

	// Running state
	if m.running {
		sb.WriteString(fmt.Sprintf("  %s Running %s ...\n",
			m.spinner.View(),
			selectedStyle.Render(m.chosen)))
		sb.WriteString("\n" + dimStyle.Render("  Press 'q' to force quit") + "\n")
		return sb.String()
	}

	// Output state
	if m.output != "" || m.err != nil {
		header := greenBold.Render(fmt.Sprintf("Result: %s", m.chosen))
		sb.WriteString(header + "\n\n")

		if m.ready {
			m.viewport.SetContent(m.renderOutput())
			sb.WriteString(m.viewport.View())
		} else {
			sb.WriteString(m.renderOutput())
		}

		sb.WriteString("\n" + hintStyle.Render("[↑/↓: scroll]  [esc: back]  [q: quit]") + "\n")
		return sb.String()
	}

	// Script list
	sb.WriteString(greenBold.Render("Choose a script:") + "\n\n")

	for i, script := range m.scripts {
		prefix := "  "
		style := normalStyle

		if m.cursor == i {
			prefix = greenBold.Render("▸ ")
			style = selectedStyle
		}

		sb.WriteString(fmt.Sprintf("%s%s\n", prefix, style.Render(script)))
	}

	sb.WriteString("\n" + hintStyle.Render("[↑/↓: navigate]  [enter: run]  [q: quit]") + "\n")
	return sb.String()
}
