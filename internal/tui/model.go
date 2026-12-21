// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package tui is gapdiff's terminal screen: it shows each prompt of a
// session and turns key presses into answers.
package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// Model is the Bubble Tea model for one side of a comparison.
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

// New starts a comparison of doc, shown under fileName.
func New(fileName string, doc text.Document) Model {
	s := session.New(doc)
	return Model{name: fileName, doc: doc, session: s, prompt: s.Prompt(), width: 80, height: 24}
}

// Init starts no command. The first screen needs only the prompt.
func (m Model) Init() tea.Cmd { return nil }

// Update handles a key press or a new terminal size.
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
	end := m.doc.Lines.Len()
	page := max(1, m.height/2)
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.help = !m.help
	case "s", "d":
		// An answer is about the colour, the words and the step number, so
		// it counts only while the screen shows all of them.
		if m.tooSmall() {
			break
		}
		if k == "s" {
			m.session.Answer(session.Same)
		} else {
			m.session.Answer(session.Different)
		}
	case "u":
		m.session.Undo()
	case "j", "down", "n":
		m = m.move(1)
	case "k", "up", "p":
		m = m.move(-1)
	case "pgdown":
		m = m.move(page)
	case "pgup":
		m = m.move(-page)
	case "G", "end":
		m = m.move(end)
	case "g", "home":
		m = m.move(-end)
	}
	step := m.prompt.Step
	m.prompt = m.session.Prompt()
	if m.prompt.Step != step {
		m.hunk = 0
	}
	return m, nil
}

func (m Model) move(delta int) Model {
	if m.prompt.Kind == session.Done {
		m.hunk = min(max(m.hunk+delta, 0), max(len(m.prompt.Hunks)-1, 0))
		return m
	}
	m.session.Move(delta)
	return m
}
