// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package tui is gapdiff's terminal screen: it shows each prompt of a
// session and turns key presses into answers.
package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// Model is the Bubble Tea model for one side of a comparison.
type Model struct {
	name    string
	doc     *text.Document
	session *session.Session
	prompt  session.Prompt
	width   int
	height  int
	help    bool
	hunk    int
	find    find
}

// find is the search for the other screen's words in a realign round.
type find struct {
	open  bool
	typed string
	// note says why the last Enter did not move the cursor. The next key
	// clears it.
	note string
}

// maxTyped is the length of three words of 8 letters, the longest in the word
// list, with a space after each.
const maxTyped = 27

// New starts a comparison of doc, shown under fileName.
func New(fileName string, doc *text.Document) Model {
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
	if m.doc.Err() != nil {
		if k == "q" || k == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	}
	end := m.doc.Facts.Lines
	page := max(1, m.height/2)
	if m.find.open && !m.tooSmall() && k != "ctrl+c" {
		return m.typeWords(k), nil
	}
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
	case "/":
		m.find.open = m.prompt.Kind == session.Realign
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
		m.find = find{}
	}
	return m, nil
}

// typeWords handles a key while the person types the other screen's words.
func (m Model) typeWords(k string) Model {
	f := &m.find
	f.note = ""
	// People type the capitals on the other screen with Shift held, and some
	// terminals then report Shift with Space, Enter and Backspace too.
	switch k = strings.TrimPrefix(k, "shift+"); k {
	case "esc":
		m.find = find{}
	case "enter":
		words := strings.Fields(f.typed)
		if len(words) != 3 {
			f.note = "Type three words: " + f.typed
			break
		}
		if i := slices.IndexFunc(words, func(w string) bool { return !fingerprint.IsWord(w) }); i >= 0 {
			f.note = "gapdiff never shows this word: " + words[i]
			break
		}
		if m.session.Find([3]string(words)) {
			m.prompt = m.session.Prompt()
			m.find = find{}
		} else {
			// The next words are for another place.
			m.find = find{open: true, note: "No match in this file: " + f.typed}
		}
	case "backspace", "ctrl+h":
		f.typed = f.typed[:max(len(f.typed)-1, 0)]
	default:
		if k == "space" {
			k = " "
		}
		k = strings.ToLower(k)
		if len(k) == 1 && (k == " " || k >= "a" && k <= "z") && len(f.typed) < maxTyped {
			f.typed += k
		}
	}
	return m
}

func (m Model) move(delta int) Model {
	if m.prompt.Kind == session.Done {
		m.hunk = min(max(m.hunk+delta, 0), max(len(m.prompt.Hunks)-1, 0))
		return m
	}
	m.session.Move(delta)
	return m
}
