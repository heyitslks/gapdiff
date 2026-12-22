// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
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

// nameGap is the least number of columns between the three words and the
// colour's name, one more than between two spaced words.
const nameGap = 4

// A terminal of at least minWidth by minHeight shows everything two people
// compare: the step number, the colour's name, the three words, and every
// format fact of a result. A smaller one shows a notice and takes no answer.
const (
	minWidth  = 60
	minHeight = 12
)

func (m Model) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

// View draws the screen for the current prompt.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "gapdiff " + ansi.Strip(visible([]byte(m.name), 200))
	return v
}

func (m Model) render() string {
	w, h := max(m.width, 1), max(m.height, 1)
	screen := m.screen(w, h)
	// Drawing reads the file again, so only now is it known whether what the
	// screen shows is true.
	if err := m.doc.Err(); err != nil {
		return frame([]string{
			bold.Render("No result"),
			"gapdiff stopped: " + visible([]byte(err.Error()), w),
			"Quit, and start again on both machines.",
		}, bold.Render("q")+" "+faint.Render("quit"), w, h)
	}
	return screen
}

func (m Model) screen(w, h int) string {
	if m.tooSmall() {
		return frame([]string{
			bold.Render("Terminal too small"),
			fmt.Sprintf("Need %d x %d.", minWidth, minHeight),
			fmt.Sprintf("Have %d x %d.", m.width, m.height),
			"s and d are off.",
		}, bold.Render("q")+" "+faint.Render("quit"), w, h)
	}
	compact := h < compactBelow
	gap := func(lines []string) []string {
		if compact {
			return lines
		}
		return append(lines, "")
	}

	top := gap([]string{m.header(w)})
	top = gap(append(top, m.question()...))
	height := 3
	if compact {
		height = 1
	}
	top = gap(append(top, m.block(w, height)...))

	var body []string
	if rows := h - len(top) - 1; rows > 0 {
		body = m.body(w, rows)
	}
	return frame(slices.Concat(top, body), m.footer(), w, h)
}

// frame fits lines and the footer under them into w columns and h rows.
func frame(lines []string, footer string, w, h int) string {
	if len(lines) > h-1 {
		lines = lines[:max(h-1, 0)]
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines, footer)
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
	compare := "Both press s if the colour and words match, d if not."
	switch p.Kind {
	case session.Bytes:
		return []string{bold.Render("Whole file, exact bytes"), faint.Render(compare)}
	case session.Rest:
		q := fmt.Sprintf("Everything from line %d on", p.From+1)
		switch p.From {
		case 0:
			q = "Every line, ignoring line endings, BOM and final newline"
		case p.To:
			q = fmt.Sprintf("Everything after line %d, where this file ends", p.From)
		}
		return []string{bold.Render(q), faint.Render(compare)}
	case session.Search:
		return []string{bold.Render(rangeQuestion(p)), faint.Render(compare)}
	case session.Realign:
		how := faint.Render("Both move j/k until colour and words match, then press s.")
		switch f := m.find; {
		case f.note != "":
			how = f.note
		case f.open:
			how = "The other screen's words: " + f.typed + "_"
		}
		return []string{bold.Render("Move to where both files agree again"), how}
	case session.Done:
		// The result, below.
	}
	switch p.Outcome {
	case session.Identical:
		return []string{bold.Render("Result"), faint.Render("The file is byte for byte the same on both machines.")}
	case session.FormatOnly:
		return []string{bold.Render("Result"), faint.Render("Same lines. Compare the format facts with the other screen.")}
	case session.Differs:
		// The list of places, below.
	}
	return []string{bold.Render("Result"), faint.Render(fmt.Sprintf("This file differs in %s. Browse them with n and p.", plural(len(p.Hunks), "place")))}
}

func rangeQuestion(p session.Prompt) string {
	var q string
	switch p.To {
	case 0:
		return "The first lines, but this file is empty"
	case p.From:
		return fmt.Sprintf("The lines after line %d, where this file ends", p.From)
	case p.From + 1:
		q = fmt.Sprintf("Line %d", p.From+1)
	default:
		q = fmt.Sprintf("Lines %d to %d", p.From+1, p.To)
	}
	if p.Cut {
		q += ", where this file ends"
	}
	return q
}

// block paints the fingerprint's colour behind its three words, with the
// colour's name at the right edge, or shows the outcome once the comparison
// is done.
func (m Model) block(w, height int) []string {
	p := m.prompt
	style, name, room := outcome, "", w
	label := map[session.Outcome]string{
		session.Identical:  "IDENTICAL",
		session.FormatOnly: "SAME TEXT, DIFFERENT FORMAT",
		session.Differs:    "DIFFERENT",
	}[p.Outcome]
	if p.Kind != session.Done {
		c := p.Fingerprint.Colour
		fg := lipgloss.Color("#000000")
		if c.Dark() {
			fg = lipgloss.Color("#FFFFFF")
		}
		style = lipgloss.NewStyle().Bold(true).Background(lipgloss.Color(c.Hex())).Foreground(fg)
		label = strings.ToUpper(strings.Join(p.Fingerprint.Words[:], " "))
		// People compare the name too, because a terminal with few colours
		// draws another shade, or none, behind the words.
		name = c.String() + " "
		room = w - 2*(len(name)+nameGap)
	}
	rows := make([]string, max(height, 1))
	middle := (len(rows) - 1) / 2
	rows[middle] = spaced(label, room)
	centred := style.Width(w).Align(lipgloss.Center)
	for i, r := range rows {
		rows[i] = centred.Render(ansi.Truncate(r, w, ""))
	}
	if name != "" {
		rows[middle] = ansi.Truncate(rows[middle], w-len(name), "") + style.Bold(false).Render(name)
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

// body fills the rows under the block: the help, or this side's file with
// the format facts or the list of places above it on a result.
func (m Model) body(w, rows int) []string {
	if m.help {
		return helpText
	}
	var above []string
	if p := m.prompt; p.Kind == session.Done {
		switch p.Outcome {
		case session.Identical:
			// Only the file.
		case session.FormatOnly:
			above = append(m.facts(factSpansOnScreen), "")
		case session.Differs:
			above = append(m.places(rows/3), "")
		}
	}
	// On a short terminal the facts or places can fill every row, and the
	// file gets none.
	fileRows := max(rows-len(above), 0)
	return append(above, m.pane(m.fileView(fileRows), w, fileRows)...)
}

var helpText = []string{
	bold.Render("The one rule: both people press the same key."),
	"",
	"  s  both screens show the same colour and words",
	"  d  the screens differ",
	"  u  undo the last step after a wrong key",
	"  /  type the other screen's words to move the cursor there",
	"Compare the colour's name and the three words, not the shade.",
	"Check that both screens show the same step number.",
	"The file lines can differ between screens. That is fine.",
	"│ marks lines behind the colour and words, ▶ the cursor.",
	"≠ marks lines on this side that differ.",
}

// factSpansOnScreen is how many ranges of CRLF lines the result screen
// lists. The printed result lists all of them.
const factSpansOnScreen = 3

// facts are the format facts of this side's file. Together with the lines
// they determine the file's bytes, so after "same lines, different format"
// the two sides differ in at least one fact. maxSpans limits the list of
// CRLF lines, and a negative maxSpans lists them all.
func (m Model) facts(maxSpans int) []string {
	f := m.doc.Facts
	yes := map[bool]string{true: "yes", false: "no"}
	final := yes[f.FinalNewline]
	if f.LoneCR {
		final = "no, the last line ends in CR"
	}
	rows := []string{"Line endings     " + f.LineEnding.String()}
	if len(m.doc.CRLF) > 0 {
		rows = append(rows, "CRLF on lines    "+spans(m.doc.CRLF, maxSpans))
	}
	return append(rows,
		"Final newline    "+final,
		"Byte order mark  "+yes[f.BOM],
		"Size             "+plural(f.Bytes, "byte"),
		"Lines            "+strconv.Itoa(f.Lines),
	)
}

func spans(all []text.Span, limit int) string {
	shown := all
	if limit >= 0 && len(all) > limit {
		shown = all[:limit]
	}
	parts := make([]string, len(shown))
	for i, s := range shown {
		parts[i] = strconv.Itoa(s.Start + 1)
		if s.End > s.Start+1 {
			parts[i] += " to " + strconv.Itoa(s.End)
		}
	}
	out := strings.Join(parts, ", ")
	if more := len(all) - len(shown); more > 0 {
		out += fmt.Sprintf(" and %d more, quit to print all", more)
	}
	return out
}

// places lists at most rows of the places that differ, around the selected
// one.
func (m Model) places(rows int) []string {
	hs := m.prompt.Hunks
	rows = min(len(hs), max(1, rows))
	first := min(max(0, m.hunk-rows/2), len(hs)-rows)
	var out []string
	for i := first; i < first+rows; i++ {
		mark := "  "
		if i == m.hunk {
			mark = bold.Render("› ")
		}
		out = append(out, fmt.Sprintf("%s%d  %s", mark, i+1, describe(hs[i])))
	}
	return out
}

// fileView is what the file pane shows for one prompt: which of this side's
// lines the colour and words stand for, and which differ.
type fileView struct {
	covered session.Hunk   // the lines behind the colour and words, marked │
	cursor  bool           // covered.Start is the realign cursor, marked ▶
	differ  []session.Hunk // marked ≠, an empty one stands for lines only the other side has
	top     int            // the line the pane starts at
	focus   int            // a line the pane must show
}

// fileView decides what a pane of rows lines shows for the current prompt.
func (m Model) fileView(rows int) fileView {
	p := m.prompt
	v := fileView{covered: session.Hunk{Start: p.From, End: p.To}, differ: p.Hunks}
	switch p.Kind {
	case session.Bytes:
		// The file from its first line.
	case session.Rest:
		v.top, v.focus = p.From-2, p.From
	case session.Search:
		// The range from two lines above it. A range too long for the pane
		// keeps its end two thirds down, where the search moves it.
		v.top, v.focus = p.From-2, p.To
		if p.To-v.top >= rows {
			v.top = p.To - 2*rows/3
		}
	case session.Realign:
		// The cursor a third down, or higher to keep the first differing line
		// in view while the three lines behind the fingerprint still fit.
		v.cursor = true
		if p.From > p.Start {
			v.differ = append(slices.Clip(p.Hunks), session.Hunk{Start: p.Start, End: p.From})
		}
		v.top, v.focus = p.From-rows/3, p.From
		if s := max(0, p.Start-2); p.From-s <= rows-3 {
			v.top = min(v.top, s)
		}
	case session.Done:
		if p.Outcome == session.Differs {
			h := p.Hunks[m.hunk]
			v.top, v.focus = h.Start-2, h.Start
		}
	}
	return v
}

// pane draws v in rows lines: one row per line, one for the end of the file,
// and one above each place where the other side has extra lines. It works
// out which rows are in view without visiting the rest of the file.
func (m Model) pane(v fileView, w, rows int) []string {
	var extras []int
	for _, h := range v.differ {
		if h.Start == h.End {
			extras = append(extras, h.Start)
		}
	}
	slices.Sort(extras)
	extras = slices.Compact(extras)
	// rowOf is the row a line is on: its number, plus one for each extra row
	// at or above it.
	rowOf := func(line int) int {
		above, at := slices.BinarySearch(extras, line)
		if at {
			above++
		}
		return line + above
	}
	n := m.doc.Facts.Lines
	total := n + 1 + len(extras)

	// The pane starts at v.top, on the extra row above that line if it has
	// one, and scrolls down as far as v.focus needs.
	top := 0
	if t := max(v.top, 0); t <= n {
		top, _ = slices.BinarySearch(extras, t)
		top += t
	}
	focus := 0
	if v.focus >= 0 && v.focus <= n {
		focus = rowOf(v.focus)
	}
	top = max(0, min(max(top, focus-rows+1), total-rows))
	end := min(top+max(rows, 0), total)

	first := sort.Search(n+1, func(line int) bool { return rowOf(line) >= top })
	heads := m.doc.Heads(min(first, n), min(first+max(rows, 0), n), headSize(w))

	var out []string
	for line := first; line <= n; line++ {
		// A line's extra row is the row above it.
		row := rowOf(line)
		if _, extra := slices.BinarySearch(extras, line); extra && row > top && row <= end {
			out = append(out, differs.Render("+ the other side has extra lines here"))
		}
		if row >= end {
			break
		}
		var head text.Head
		if line < n {
			head = heads[line-first]
		}
		out = append(out, m.lineRow(v.mark(line), line, head, inside(v.covered, line), w))
	}
	return out
}

func (v fileView) mark(i int) string {
	switch {
	case v.cursor && i == v.covered.Start:
		return "▶"
	case inside(v.covered, i):
		return "│"
	case slices.ContainsFunc(v.differ, func(h session.Hunk) bool { return inside(h, i) }):
		return differs.Render("≠")
	}
	return " "
}

func inside(h session.Hunk, i int) bool { return i >= h.Start && i < h.End }

func (m Model) lineRow(mark string, i int, head text.Head, highlight bool, w int) string {
	n := m.doc.Facts.Lines
	digits := len(strconv.Itoa(n))
	if i == n {
		return fmt.Sprintf("%s %*s  %s", mark, digits, "", faint.Render("(end of file)"))
	}
	num := fmt.Sprintf("%*d", digits, i+1)
	line := visibleHead(head, w)
	if highlight {
		num, line = window.Render(num), window.Render(line)
	} else {
		num = faint.Render(num)
	}
	return fmt.Sprintf("%s %s  %s", mark, num, line)
}

func describe(h session.Hunk) string {
	switch {
	case h.Start == 0 && h.End == 0:
		return "Before line 1, the other side has extra lines"
	case h.Start == h.End:
		return fmt.Sprintf("After line %d, the other side has extra lines", h.Start)
	case h.End == h.Start+1:
		return fmt.Sprintf("Line %d", h.Start+1)
	}
	return fmt.Sprintf("Lines %d to %d", h.Start+1, h.End)
}

func (m Model) footer() string {
	keys := m.keys()
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = bold.Render(k.k) + " " + faint.Render(k.what)
	}
	return strings.Join(parts, "  ")
}

type footerKey struct{ k, what string }

// keys are the keys that the footer names.
func (m Model) keys() []footerKey {
	var keys []footerKey
	switch m.prompt.Kind {
	case session.Realign:
		if m.find.open {
			return []footerKey{{"Enter", "find"}, {"Esc", "cancel"}}
		}
		keys = []footerKey{{"j/k", "move"}, {"/", "find words"}, {"s", "same"}}
	case session.Done:
		if len(m.prompt.Hunks) > 0 {
			keys = []footerKey{{"n/p", "browse"}}
		}
	default:
		keys = []footerKey{{"s", "same"}, {"d", "different"}}
	}
	if m.prompt.Step > 1 {
		keys = append(keys, footerKey{"u", "undo"})
	}
	return append(keys, footerKey{"?", "help"}, footerKey{"q", "quit"})
}

// Result is a plain-text summary of a finished comparison, or "" before
// the comparison ends or when the document has an error.
func (m Model) Result() string {
	p := m.prompt
	if p.Kind != session.Done || m.doc.Err() != nil {
		return ""
	}
	name := ansi.Strip(visible([]byte(m.name), 200))
	var b strings.Builder
	switch p.Outcome {
	case session.Identical:
		fmt.Fprintf(&b, "%s: identical on both machines\n", name)
	case session.FormatOnly:
		fmt.Fprintf(&b, "%s: same lines, different format\n", name)
		for _, f := range m.facts(-1) {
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

// Outcome is the result of a finished comparison, or 0 before the comparison
// ends or when the document has an error.
func (m Model) Outcome() session.Outcome {
	if m.doc.Err() != nil {
		return 0
	}
	return m.prompt.Outcome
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
	case n < 999_950:
		// From 999,950 bytes on, one decimal place rounds up to 1000.0 kB.
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	case n < 999_950_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}
