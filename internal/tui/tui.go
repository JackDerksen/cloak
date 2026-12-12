// Package tui is the picker: themes on the left, a preview drawn in the
// theme's own colours on the right, and what applying would change below.
package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/JackDerksen/cloak/internal/apply"
	"github.com/JackDerksen/cloak/internal/env"
	"github.com/JackDerksen/cloak/internal/theme"
)

// The picker's own chrome is viis, whichever theme is selected.
var (
	text   = lipgloss.Color("#E2E2E3")
	muted  = lipgloss.Color("#9A97A1")
	rule   = lipgloss.Color("#413E46")
	accent = lipgloss.Color("#B4BEFE")
	danger = lipgloss.Color("#FC808F")

	textStyle   = lipgloss.NewStyle().Foreground(text)
	mutedStyle  = lipgloss.NewStyle().Foreground(muted)
	boldStyle   = textStyle.Bold(true)
	dangerStyle = lipgloss.NewStyle().Foreground(danger)
)

type keyMap struct {
	Up, Down, Top, Bottom, Apply, Undo, Quit key.Binding
}

func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Apply, k.Undo, k.Quit}
}
func (k keyMap) FullHelp() [][]key.Binding { return [][]key.Binding{k.ShortHelp()} }

var keys = keyMap{
	Up:     key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("up/k", "previous")),
	Down:   key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("down/j", "next")),
	Top:    key.NewBinding(key.WithKeys("g", "home")),
	Bottom: key.NewBinding(key.WithKeys("G", "end")),
	Apply:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply")),
	Undo:   key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "undo")),
	Quit:   key.NewBinding(key.WithKeys("q", "esc", "ctrl+c"), key.WithHelp("q", "quit")),
}

type model struct {
	env      *env.Env
	themes   []*theme.Theme
	selected int
	current  string
	plans    []apply.Plan
	planErr  string
	message  string
	failed   bool
	applied  []apply.Plan // what the last apply changed, for its reload hints
	width    int
	height   int
	help     help.Model
}

func Run(e *env.Env, themes []*theme.Theme) error {
	m := model{env: e, themes: themes, current: apply.Current(e), help: help.New()}
	for i, t := range themes {
		if t.Slug == m.current {
			m.selected = i
		}
	}
	m.help.Styles.ShortKey = textStyle
	m.help.Styles.ShortDesc = mutedStyle
	m.help.Styles.ShortSeparator = mutedStyle
	m.replan()
	_, err := tea.NewProgram(m).Run()
	return err
}

func (m *model) replan() {
	selected, err := apply.SelectedTools(m.env, nil)
	if err != nil {
		m.planErr = err.Error()
		return
	}
	m.planErr = ""
	m.plans = apply.PlanAll(m.env, m.themes[m.selected], selected)
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		n := len(m.themes)
		switch {
		case key.Matches(msg, keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, keys.Down):
			m.choose((m.selected + 1) % n)
		case key.Matches(msg, keys.Top):
			m.choose(0)
		case key.Matches(msg, keys.Bottom):
			m.choose(n - 1)
		case key.Matches(msg, keys.Up):
			m.choose((m.selected + n - 1) % n)
		case key.Matches(msg, keys.Apply):
			m.apply()
		case key.Matches(msg, keys.Undo):
			m.undo()
		}
	}
	return m, nil
}

func (m *model) choose(i int) {
	if i != m.selected {
		m.selected, m.message, m.applied = i, "", nil
		m.replan()
	}
}

func (m *model) apply() {
	t := m.themes[m.selected]
	m.applied = nil
	if _, err := apply.Commit(m.env, t, m.plans); err != nil {
		m.message, m.failed = err.Error(), true
		return
	}
	m.current, m.message, m.failed = t.Slug, "Applied "+t.Name, false
	for _, p := range m.plans {
		if len(p.Changed()) > 0 {
			m.applied = append(m.applied, p)
		}
		if p.Status == apply.Failed {
			m.message, m.failed = "Applied "+t.Name+", except where marked", true
		}
	}
	m.replan()
}

func (m *model) undo() {
	m.applied = nil
	lines, err := apply.Undo(m.env)
	if err != nil {
		m.message, m.failed = err.Error(), true
	} else {
		m.message, m.failed = fmt.Sprintf("Undid the last apply (%d files)", len(lines)), false
	}
	m.current = apply.Current(m.env)
	m.replan()
}

func (m model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "cloak"
	return v
}

func (m model) render() string {
	if m.width == 0 {
		return ""
	}
	status := m.statusView()
	footer := lipgloss.NewStyle().Padding(0, 1).Render(m.help.View(keys))
	bodyHeight := max(m.height-lipgloss.Height(status)-lipgloss.Height(footer), 6)

	list := m.listView(bodyHeight)
	listWidth := lipgloss.Width(list)
	preview := previewView(m.themes[m.selected], max(m.width-listWidth, 20), bodyHeight)
	body := lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Height(bodyHeight).Render(list), preview)
	return lipgloss.JoinVertical(lipgloss.Left, body, status, footer)
}

// listView shows as many themes as fit, scrolling to keep the selected one in
// view. Its width does not change as it scrolls, so the preview stays put.
func (m model) listView(height int) string {
	n := len(m.themes)
	rows := max(height-4, 3) // padding and heading
	start, end := 0, n
	if n > rows {
		start = min(max(m.selected-rows/2, 0), n-rows)
		end = start + rows
	}
	width := 0
	for _, t := range m.themes {
		width = max(width, lipgloss.Width(t.Name)+len("    current"))
	}
	lines := []string{mutedStyle.Render("Themes"), ""}
	for i := start; i < end; i++ {
		t := m.themes[i]
		switch {
		case i == start && start > 0:
			lines = append(lines, mutedStyle.Render(fmt.Sprintf("  %d more", start+1)))
			continue
		case i == end-1 && end < n:
			lines = append(lines, mutedStyle.Render(fmt.Sprintf("  %d more", n-end+1)))
			continue
		}
		marker, name := "  ", textStyle.Render(t.Name)
		if i == m.selected {
			marker, name = lipgloss.NewStyle().Foreground(accent).Render("> "), boldStyle.Render(t.Name)
		}
		line := marker + name
		if t.Slug == m.current {
			line += mutedStyle.Render("  current")
		}
		lines = append(lines, line)
	}
	return lipgloss.NewStyle().Padding(1, 3, 1, 1).Width(width + 4).Render(strings.Join(lines, "\n"))
}

func (m model) statusView() string {
	width := max(m.width-2, 10)
	lines := []string{lipgloss.NewStyle().Foreground(rule).Render(strings.Repeat("─", width))}
	fit := func(s string) string { return ansi.Truncate(s, width, "...") }

	switch {
	case m.planErr != "":
		lines = append(lines, dangerStyle.Render(fit(m.planErr)))
	case len(m.plans) == 0:
		lines = append(lines, mutedStyle.Render("No tools found to theme."))
	case len(m.applied) > 0:
		style := boldStyle
		if m.failed {
			style = dangerStyle
		}
		lines = append(lines, style.Render(m.message))
		for _, p := range m.applied {
			lines = append(lines, fit(textStyle.Render(fmt.Sprintf("  %-9s", p.Tool.Title()))+mutedStyle.Render(p.Reload)))
		}
	default:
		files, tools := 0, 0
		for _, p := range m.plans {
			if n := len(p.Changed()); n > 0 {
				files, tools = files+n, tools+1
			}
		}
		heading := "Every tool already uses this theme"
		if files > 0 {
			heading = fmt.Sprintf("Enter changes %s in %s", plural(files, "file"), plural(tools, "tool"))
		}
		lines = append(lines, mutedStyle.Render(heading))
		lines = append(lines, m.toolGrid(width)...)
		for _, p := range m.plans {
			if p.Status != apply.Ready {
				style := mutedStyle
				if p.Status == apply.Failed {
					style = dangerStyle
				}
				lines = append(lines, fit(style.Render(fmt.Sprintf("  %s: %s", p.Tool.Title(), p.Summary()))))
			}
		}
		if m.message != "" {
			style := boldStyle
			if m.failed {
				style = dangerStyle
			}
			lines = append(lines, fit(style.Render(m.message)))
		}
	}
	return lipgloss.NewStyle().Padding(0, 1).Render(strings.Join(lines, "\n"))
}

// toolGrid lays the tools out in columns, each with a short state.
func (m model) toolGrid(width int) []string {
	const cell = 24
	cols := max(width/cell, 1)
	var rows []string
	var row strings.Builder
	for i, p := range m.plans {
		state, style := "unchanged", mutedStyle
		switch {
		case p.Status == apply.Skipped:
			state = "skipped"
		case p.Status == apply.Failed:
			state, style = "error", dangerStyle
		case len(p.Changed()) > 0:
			state, style = plural(len(p.Changed()), "file"), textStyle
		}
		entry := textStyle.Render(fmt.Sprintf("  %-9s", p.Tool.Title())) + style.Render(state)
		row.WriteString(entry + strings.Repeat(" ", max(cell-lipgloss.Width(entry), 1)))
		if (i+1)%cols == 0 || i == len(m.plans)-1 {
			rows = append(rows, strings.TrimRight(row.String(), " "))
			row.Reset()
		}
	}
	return rows
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
