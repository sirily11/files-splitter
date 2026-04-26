package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sirily11/files-spliter/internal/splitter"
)

type state int

const (
	stateFolder state = iota
	stateSize
	stateScanning
	stateConfirm
	stateCopying
	stateDone
	stateError
)

var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7D56F4"))
	errorStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF5F87"))
	subtleStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#7E7E7E"))
	successStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#5FD787"))
	warnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFB454"))
)

type Model struct {
	state       state
	folderInput textinput.Model
	sizeInput   textinput.Model
	spinner     spinner.Model
	progress    progress.Model
	inputErr    string
	source      string
	targetSize  int64
	plan        splitter.Plan
	err         error
	bytesDone   int64
	filesDone   int
	progressCh  chan splitter.Progress
	cancelCopy  context.CancelFunc
	width       int
}

func New() Model {
	folder := textinput.New()
	folder.Placeholder = "/path/to/folder"
	folder.CharLimit = 1024
	folder.Width = 60
	folder.Focus()

	size := textinput.New()
	size.Placeholder = "100MB"
	size.CharLimit = 32
	size.Width = 30

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#7D56F4"))

	pr := progress.New(progress.WithDefaultGradient())
	pr.Width = 60

	return Model{
		state:       stateFolder,
		folderInput: folder,
		sizeInput:   size,
		spinner:     sp,
		progress:    pr,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.spinner.Tick)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		w := msg.Width - 8
		if w > 80 {
			w = 80
		}
		if w < 20 {
			w = 20
		}
		m.progress.Width = w
		return m, nil
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			if m.cancelCopy != nil {
				m.cancelCopy()
			}
			return m, tea.Quit
		}
	}

	switch m.state {
	case stateFolder:
		return m.updateFolder(msg)
	case stateSize:
		return m.updateSize(msg)
	case stateScanning:
		return m.updateScanning(msg)
	case stateConfirm:
		return m.updateConfirm(msg)
	case stateCopying:
		return m.updateCopying(msg)
	case stateDone, stateError:
		if _, ok := msg.(tea.KeyMsg); ok {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m Model) updateFolder(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.Type {
		case tea.KeyEnter:
			path := strings.TrimSpace(m.folderInput.Value())
			if path == "" {
				m.inputErr = "folder path is required"
				return m, nil
			}
			abs, err := filepath.Abs(expandHome(path))
			if err != nil {
				m.inputErr = err.Error()
				return m, nil
			}
			info, err := os.Stat(abs)
			if err != nil {
				m.inputErr = err.Error()
				return m, nil
			}
			if !info.IsDir() {
				m.inputErr = "path is not a directory"
				return m, nil
			}
			m.source = abs
			m.inputErr = ""
			m.folderInput.Blur()
			cmd := m.sizeInput.Focus()
			m.state = stateSize
			return m, cmd
		case tea.KeyEsc:
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.folderInput, cmd = m.folderInput.Update(msg)
	return m, cmd
}

func (m Model) updateSize(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.Type {
		case tea.KeyEnter:
			bytes, err := splitter.ParseSize(m.sizeInput.Value())
			if err != nil {
				m.inputErr = err.Error()
				return m, nil
			}
			m.targetSize = bytes
			m.inputErr = ""
			m.sizeInput.Blur()
			m.state = stateScanning
			return m, tea.Batch(m.spinner.Tick, m.scanCmd())
		case tea.KeyEsc:
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.sizeInput, cmd = m.sizeInput.Update(msg)
	return m, cmd
}

func (m Model) scanCmd() tea.Cmd {
	source := m.source
	target := m.targetSize
	return func() tea.Msg {
		plan, err := splitter.BuildPlan(source, target)
		return scanDoneMsg{plan: plan, err: err}
	}
}

func (m Model) updateScanning(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case scanDoneMsg:
		if msg.err != nil {
			m.err = msg.err
			m.state = stateError
			return m, nil
		}
		m.plan = msg.plan
		m.state = stateConfirm
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateConfirm(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "y", "Y", "enter":
			if len(m.plan.Bins) == 0 {
				return m, tea.Quit
			}
			ctx, cancel := context.WithCancel(context.Background())
			m.cancelCopy = cancel
			m.progressCh = make(chan splitter.Progress, 64)
			go splitter.Run(ctx, m.plan, m.progressCh)
			m.state = stateCopying
			return m, tea.Batch(waitProgressCmd(m.progressCh), m.progress.SetPercent(0))
		case "n", "N", "q", "esc":
			return m, tea.Quit
		}
	}
	return m, nil
}

func waitProgressCmd(ch <-chan splitter.Progress) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-ch
		if !ok {
			return copyDoneMsg{}
		}
		return progressMsg(p)
	}
}

func (m Model) updateCopying(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case progressMsg:
		if msg.Err != nil {
			m.err = msg.Err
			m.state = stateError
			return m, waitProgressCmd(m.progressCh)
		}
		m.bytesDone += msg.BytesCopied
		m.filesDone += msg.FilesDone
		var ratio float64
		if total := m.plan.TotalToCopy(); total > 0 {
			ratio = float64(m.bytesDone) / float64(total)
		}
		return m, tea.Batch(m.progress.SetPercent(ratio), waitProgressCmd(m.progressCh))
	case copyDoneMsg:
		if m.state != stateError {
			m.state = stateDone
		}
		return m, m.progress.SetPercent(1.0)
	case progress.FrameMsg:
		newModel, cmd := m.progress.Update(msg)
		if pm, ok := newModel.(progress.Model); ok {
			m.progress = pm
		}
		return m, cmd
	case tea.KeyMsg:
		if msg.String() == "esc" {
			if m.cancelCopy != nil {
				m.cancelCopy()
			}
		}
	}
	return m, nil
}

func (m Model) View() string {
	switch m.state {
	case stateFolder:
		return m.viewFolder()
	case stateSize:
		return m.viewSize()
	case stateScanning:
		return m.viewScanning()
	case stateConfirm:
		return m.viewConfirm()
	case stateCopying:
		return m.viewCopying()
	case stateDone:
		return m.viewDone()
	case stateError:
		return m.viewError()
	}
	return ""
}

func (m Model) viewFolder() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("files-spliter") + "\n\n")
	b.WriteString("Source folder to split:\n")
	b.WriteString(m.folderInput.View() + "\n")
	if m.inputErr != "" {
		b.WriteString(errorStyle.Render(m.inputErr) + "\n")
	}
	b.WriteString("\n" + subtleStyle.Render("enter to continue · esc to quit"))
	return b.String()
}

func (m Model) viewSize() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("files-spliter") + "\n\n")
	b.WriteString(subtleStyle.Render("source: "+m.source) + "\n\n")
	b.WriteString("Target folder size (e.g. 500MB, 1.5GB, 1024):\n")
	b.WriteString(m.sizeInput.View() + "\n")
	if m.inputErr != "" {
		b.WriteString(errorStyle.Render(m.inputErr) + "\n")
	}
	b.WriteString("\n" + subtleStyle.Render("enter to scan · esc to quit"))
	return b.String()
}

func (m Model) viewScanning() string {
	return fmt.Sprintf("%s Scanning %s …\n", m.spinner.View(), m.source)
}

func (m Model) viewConfirm() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Plan") + "\n\n")
	b.WriteString(fmt.Sprintf("Source:        %s\n", m.source))
	b.WriteString(fmt.Sprintf("Target size:   %s per folder\n", splitter.FormatSize(m.targetSize)))
	b.WriteString(fmt.Sprintf("Total files:   %d (%s)\n", m.plan.TotalFiles, splitter.FormatSize(m.plan.TotalBytes)))
	b.WriteString(fmt.Sprintf("Will create:   %d folder(s)\n", len(m.plan.Bins)))
	for _, bin := range m.plan.Bins {
		b.WriteString(fmt.Sprintf("  • %s — %d file(s), %s\n",
			filepath.Base(m.plan.BinPath(bin.Index)),
			len(bin.Files),
			splitter.FormatSize(bin.TotalSize),
		))
	}
	if len(m.plan.Skipped) > 0 {
		b.WriteString("\n" + warnStyle.Render(fmt.Sprintf("Skipping %d oversize file(s):", len(m.plan.Skipped))) + "\n")
		for _, f := range m.plan.Skipped {
			b.WriteString(fmt.Sprintf("  • %s (%s)\n", f.DstName, splitter.FormatSize(f.Size)))
		}
	}
	b.WriteString("\n")
	if len(m.plan.Bins) == 0 {
		b.WriteString(warnStyle.Render("No files to copy.") + " ")
		b.WriteString(subtleStyle.Render("press any key to exit"))
	} else {
		b.WriteString(subtleStyle.Render("[y] start  ·  [n] cancel"))
	}
	return b.String()
}

func (m Model) viewCopying() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Copying") + "\n\n")
	b.WriteString(m.progress.View() + "\n\n")
	total := m.plan.FilesToCopy()
	totalBytes := m.plan.TotalToCopy()
	b.WriteString(fmt.Sprintf("%d / %d files  ·  %s / %s\n",
		m.filesDone, total,
		splitter.FormatSize(m.bytesDone), splitter.FormatSize(totalBytes),
	))
	b.WriteString("\n" + subtleStyle.Render("ctrl+c or esc to cancel"))
	return b.String()
}

func (m Model) viewDone() string {
	var b strings.Builder
	b.WriteString(successStyle.Render("✔ Done") + "\n\n")
	b.WriteString(fmt.Sprintf("Copied %d files (%s) into %d folder(s):\n",
		m.filesDone, splitter.FormatSize(m.bytesDone), len(m.plan.Bins),
	))
	for _, bin := range m.plan.Bins {
		b.WriteString(fmt.Sprintf("  • %s\n", m.plan.BinPath(bin.Index)))
	}
	if len(m.plan.Skipped) > 0 {
		b.WriteString("\n" + warnStyle.Render(fmt.Sprintf("Skipped %d oversize file(s):", len(m.plan.Skipped))) + "\n")
		for _, f := range m.plan.Skipped {
			b.WriteString(fmt.Sprintf("  • %s (%s)\n", f.AbsPath, splitter.FormatSize(f.Size)))
		}
	}
	b.WriteString("\n" + subtleStyle.Render("press any key to exit"))
	return b.String()
}

func (m Model) viewError() string {
	var b strings.Builder
	b.WriteString(errorStyle.Render("✘ Error") + "\n\n")
	if m.err != nil {
		b.WriteString(m.err.Error() + "\n")
	}
	b.WriteString("\n" + subtleStyle.Render("press any key to exit"))
	return b.String()
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}
