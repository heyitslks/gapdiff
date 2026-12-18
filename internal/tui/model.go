package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

type Model struct {
	name    string
	doc     text.Document
	session *session.Session
	prompt  session.Prompt
	width   int
	height  int
	help    bool
	hunk    int
}

func New(fileName string, doc text.Document) Model {
	s := session.New(doc)
	return Model{name: fileName, doc: doc, session: s, prompt: s.Prompt(), width: 80, height: 24}
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.key(msg.String())
	}
	return m, nil
}

func (m Model) key(k string) (tea.Model, tea.Cmd) {
	end := len(m.doc.Lines)
	page := max(1, m.height/2)
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.help = !m.help
	case "s":
		m.session.Answer(session.Same)
	case "d":
		m.session.Answer(session.Different)
	case "u":
		m.session.Undo()
	case "j", "down", "n":
		m.move(1)
	case "k", "up", "p":
		m.move(-1)
	case "pgdown":
		m.move(page)
	case "pgup":
		m.move(-page)
	case "G", "end":
		m.move(end)
	case "g", "home":
		m.move(-end)
	}
	step := m.prompt.Step
	m.prompt = m.session.Prompt()
	if m.prompt.Step != step {
		m.hunk = 0
	}
	return m, nil
}

func (m *Model) move(delta int) {
	if m.prompt.Kind == session.Done {
		m.hunk = min(max(m.hunk+delta, 0), max(len(m.prompt.Hunks)-1, 0))
		return
	}
	m.session.Move(delta)
}
