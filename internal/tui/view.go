package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/heyitslks/gapdiff/internal/session"
)

var (
	bold      = lipgloss.NewStyle().Bold(true)
	faint     = lipgloss.NewStyle().Faint(true)
	stepStyle = lipgloss.NewStyle().Bold(true).Reverse(true)
	special   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F58231"))
	differs   = lipgloss.NewStyle().Foreground(lipgloss.Color("#E6194B")).Bold(true)
	window    = lipgloss.NewStyle().Bold(true)
	outcome   = lipgloss.NewStyle().Bold(true).Reverse(true)
)

const compactBelow = 24

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "gapdiff " + ansi.Strip(visible([]byte(m.name), 200))
	return v
}

func (m Model) render() string {
	w, h := max(m.width, 1), max(m.height, 1)
	compact := h < compactBelow
	gap := func(lines []string) []string {
		if compact {
			return lines
		}
		return append(lines, "")
	}

	top := gap([]string{m.header(w)})
	top = gap(append(top, m.question()...))
	height := 5
	if compact {
		height = 4
	}
	if m.body(w, h) == nil {
		height = max(height, min(11, h-len(top)-2))
	}
	top = gap(append(top, m.block(w, height)...))

	var body []string
	if rows := h - len(top) - 1; rows > 0 {
		body = m.body(w, rows)
	}
	lines := append(top, body...)
	if len(lines) > h-1 {
		lines = lines[:max(h-1, 0)]
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines, m.footer())
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "")
	}
	return strings.Join(lines, "\n")
}

func (m Model) header(w int) string {
	f := m.doc.Facts
	step := stepStyle.Render(fmt.Sprintf(" Step %d ", m.prompt.Step))
	left := fmt.Sprintf("gapdiff  %s  %s, %s", visible([]byte(m.name), w), plural(f.Lines, "line"), size(f.Bytes))
	room := w - lipgloss.Width(step) - 1
	left = ansi.Truncate(left, max(room, 0), "…")
	return left + strings.Repeat(" ", max(room-lipgloss.Width(left), 0)+1) + step
}

func (m Model) question() []string {
	p := m.prompt
	compare := "Both press s if the two screens match, d if not."
	switch p.Kind {
	case session.Bytes:
		return []string{bold.Render("Whole file, exact bytes"), faint.Render(compare)}
	case session.Rest:
		q := fmt.Sprintf("Everything from line %d on", p.From+1)
		if p.From == 0 {
			q = "Every line, ignoring line endings, BOM and final newline"
		} else if p.From == p.To {
			q = fmt.Sprintf("Everything after line %d, where this file ends", p.From)
		}
		return []string{bold.Render(q), faint.Render(compare)}
	case session.Search:
		return []string{bold.Render(rangeQuestion(p)), faint.Render(compare)}
	case session.Realign:
		return []string{
			bold.Render("Move to where both files agree again"),
			faint.Render("Both move j/k until the screens match, then both press s."),
		}
	}
	switch p.Outcome {
	case session.Identical:
		return []string{bold.Render("Result"), faint.Render("The file is byte for byte the same on both machines.")}
	case session.FormatOnly:
		return []string{bold.Render("Result"), faint.Render("Same lines. Compare the format facts with the other screen.")}
	}
	return []string{bold.Render("Result"), faint.Render(fmt.Sprintf("This file differs in %s. Browse them with n and p.", plural(len(p.Hunks), "place")))}
}

func rangeQuestion(p session.Prompt) string {
	var q string
	switch {
	case p.To == 0:
		return "The first lines, but this file is empty"
	case p.To == p.From:
		return fmt.Sprintf("The lines after line %d, where this file ends", p.From)
	case p.To == p.From+1:
		q = fmt.Sprintf("Line %d", p.From+1)
	default:
		q = fmt.Sprintf("Lines %d to %d", p.From+1, p.To)
	}
	if p.Cut {
		q += ", where this file ends"
	}
	return q
}

func (m Model) block(w, height int) []string {
	p := m.prompt
	style := outcome
	var title, sub string
	if p.Kind == session.Done {
		title = map[session.Outcome]string{
			session.Identical:  "IDENTICAL",
			session.FormatOnly: "SAME TEXT, DIFFERENT FORMAT",
			session.Differs:    "DIFFERENT",
		}[p.Outcome]
		title = spaced(title, w)
	} else {
		c := p.Fingerprint.Colour
		fg := lipgloss.Color("#000000")
		if c.Dark() {
			fg = lipgloss.Color("#FFFFFF")
		}
		style = lipgloss.NewStyle().Bold(true).Background(lipgloss.Color(c.Hex())).Foreground(fg)
		title = spaced(strings.ToUpper(c.String()), w)
		sub = spaced(strings.ToUpper(strings.Join(p.Fingerprint.Words[:], " ")), w)
	}
	content := []string{title, "", sub}
	if sub == "" {
		content = []string{title}
	} else if height < 5 {
		content = []string{title, sub}
	}
	above := max(0, height-len(content)) / 2
	rows := make([]string, max(height, len(content)))
	copy(rows[above:], content)
	style = style.Width(w).Align(lipgloss.Center)
	for i, r := range rows {
		rows[i] = style.Render(ansi.Truncate(r, w, ""))
	}
	return rows
}

func spaced(s string, w int) string {
	words := strings.Fields(s)
	for i, word := range words {
		words[i] = strings.Join(strings.Split(word, ""), " ")
	}
	if out := strings.Join(words, "   "); lipgloss.Width(out) <= w {
		return out
	}
	return s
}

func (m Model) body(w, rows int) []string {
	if m.help {
		return helpText
	}
	switch m.prompt.Kind {
	case session.Realign:
		return m.realignView(w, rows)
	case session.Done:
		switch m.prompt.Outcome {
		case session.FormatOnly:
			return m.facts()
		case session.Differs:
			return m.hunksView(w, rows)
		}
	}
	return nil
}

var helpText = []string{
	bold.Render("The one rule: both people press the same key."),
	"",
	"Read the colour and the three words to each other.",
	"  s  both screens show the same colour and words",
	"  d  the screens differ",
	"  u  undo the last step after a wrong key",
	"Check that both screens show the same step number.",
	"Line numbers can differ between the screens. That is fine.",
	"",
	"≠ marks lines on this side that differ.",
	"▶ and │ mark the three lines behind the colour and words.",
}

func (m Model) facts() []string {
	f := m.doc.Facts
	yes := map[bool]string{true: "yes", false: "no"}
	return []string{
		"Line endings     " + f.LineEnding.String(),
		"Final newline    " + yes[f.FinalNewline],
		"Byte order mark  " + yes[f.BOM],
		"Size             " + plural(f.Bytes, "byte"),
		"Lines            " + fmt.Sprint(f.Lines),
	}
}

func (m Model) realignView(w, rows int) []string {
	p := m.prompt
	n := len(m.doc.Lines)
	cursor := p.From
	top := max(0, cursor-rows/3)
	if s := max(0, p.Start-2); cursor-s <= rows-3 {
		top = min(top, s)
	}
	top = min(top, max(0, n+1-rows))

	var out []string
	for i := top; i <= n && len(out) < rows; i++ {
		mark := " "
		switch {
		case i == cursor:
			mark = "▶"
		case i > cursor && i < p.To:
			mark = "│"
		case i >= p.Start && i < cursor:
			mark = differs.Render("≠")
		}
		out = append(out, m.lineRow(mark, i, i >= cursor && i < max(p.To, cursor+1), w))
	}
	return out
}

func (m Model) hunksView(w, rows int) []string {
	hs := m.prompt.Hunks
	listRows := min(len(hs), max(1, rows/3))
	first := min(max(0, m.hunk-listRows/2), len(hs)-listRows)
	var out []string
	for i := first; i < first+listRows; i++ {
		mark := "  "
		if i == m.hunk {
			mark = bold.Render("› ")
		}
		out = append(out, fmt.Sprintf("%s%d  %s", mark, i+1, describe(hs[i])))
	}
	out = append(out, "")

	h := hs[m.hunk]
	extra := differs.Render("+ the other side has extra lines here")
	from, to := max(0, h.Start-2), min(len(m.doc.Lines), h.End+2)
	for i := from; i < to; i++ {
		if i == h.Start && h.Start == h.End {
			out = append(out, extra)
		}
		mark := " "
		if i >= h.Start && i < h.End {
			mark = differs.Render("≠")
		}
		out = append(out, m.lineRow(mark, i, false, w))
	}
	if h.Start == h.End && h.Start >= to {
		out = append(out, extra)
	}
	return out[:min(len(out), rows)]
}

func (m Model) lineRow(mark string, i int, highlight bool, w int) string {
	n := len(m.doc.Lines)
	digits := len(fmt.Sprint(n))
	if i == n {
		return fmt.Sprintf("%s %*s  %s", mark, digits, "", faint.Render("(end of file)"))
	}
	num := fmt.Sprintf("%*d", digits, i+1)
	line := visible(m.doc.Lines[i], w)
	if highlight {
		num, line = window.Render(num), window.Render(line)
	} else {
		num = faint.Render(num)
	}
	return fmt.Sprintf("%s %s  %s", mark, num, line)
}

func describe(h session.Hunk) string {
	switch {
	case h.Start == h.End && h.Start == 0:
		return "Before line 1, the other side has extra lines"
	case h.Start == h.End:
		return fmt.Sprintf("After line %d, the other side has extra lines", h.Start)
	case h.End == h.Start+1:
		return fmt.Sprintf("Line %d", h.Start+1)
	}
	return fmt.Sprintf("Lines %d to %d", h.Start+1, h.End)
}

func (m Model) footer() string {
	type key struct{ k, what string }
	var keys []key
	switch m.prompt.Kind {
	case session.Realign:
		keys = []key{{"j/k", "move"}, {"PgUp/PgDn", "page"}, {"s", "same"}}
	case session.Done:
		if len(m.prompt.Hunks) > 0 {
			keys = []key{{"n/p", "browse"}}
		}
	default:
		keys = []key{{"s", "same"}, {"d", "different"}}
	}
	if m.prompt.Step > 1 {
		keys = append(keys, key{"u", "undo"})
	}
	keys = append(keys, key{"?", "help"}, key{"q", "quit"})
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = bold.Render(k.k) + " " + faint.Render(k.what)
	}
	return strings.Join(parts, "  ")
}

// Result is a plain-text summary of a finished comparison, or "" before
// the comparison ends.
func (m Model) Result() string {
	p := m.prompt
	if p.Kind != session.Done {
		return ""
	}
	name := ansi.Strip(visible([]byte(m.name), 200))
	var b strings.Builder
	switch p.Outcome {
	case session.Identical:
		fmt.Fprintf(&b, "%s: identical on both machines\n", name)
	case session.FormatOnly:
		fmt.Fprintf(&b, "%s: same lines, different format\n", name)
		for _, f := range m.facts() {
			fmt.Fprintf(&b, "  %s\n", f)
		}
	case session.Differs:
		fmt.Fprintf(&b, "%s: differs in %s\n", name, plural(len(p.Hunks), "place"))
		for _, h := range p.Hunks {
			fmt.Fprintf(&b, "  %s\n", describe(h))
		}
	}
	return b.String()
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

func size(n int) string {
	switch {
	case n < 1000:
		return plural(n, "byte")
	case n < 1_000_000:
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1e6)
}
