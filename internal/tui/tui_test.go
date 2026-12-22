// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui_test

import (
	"bytes"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/text"
	"github.com/heyitslks/gapdiff/internal/tui"
)

type screen struct {
	t    *testing.T
	m    tea.Model
	w, h int
}

func open(t *testing.T, content string, w, h int) *screen {
	t.Helper()
	return show(t, text.Load([]byte(content)), w, h)
}

func show(t *testing.T, doc *text.Document, w, h int) *screen {
	t.Helper()
	s := &screen{t: t, m: tui.New("config.txt", doc), w: w, h: h}
	s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return s
}

var namedKeys = map[string]rune{
	"up": tea.KeyUp, "down": tea.KeyDown, "home": tea.KeyHome, "end": tea.KeyEnd,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
	"backspace": tea.KeyBackspace,
}

func keyPress(k string) tea.KeyPressMsg {
	if code, ok := namedKeys[k]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	if k == "shift+space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModShift}
	}
	r, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Text: k, Code: r}
}

func (s *screen) press(keys ...string) *screen {
	for _, k := range keys {
		s.m, _ = s.m.Update(keyPress(k))
	}
	return s
}

func (s *screen) raw() string { return s.m.View().Content }

func (s *screen) result() string {
	s.t.Helper()
	m, ok := s.m.(tui.Model)
	if !ok {
		s.t.Fatalf("Update returned a %T, want a tui.Model", s.m)
	}
	return m.Result()
}

func (s *screen) text() string { return ansi.Strip(s.raw()) }

func (s *screen) contains(want ...string) *screen {
	s.t.Helper()
	got := s.text()
	for _, w := range want {
		if !strings.Contains(got, w) {
			s.t.Errorf("screen lacks %q:\n%s", w, got)
		}
	}
	return s
}

func (s *screen) lacks(unwanted ...string) {
	s.t.Helper()
	got := s.text()
	for _, u := range unwanted {
		if strings.Contains(got, u) {
			s.t.Errorf("screen shows %q:\n%s", u, got)
		}
	}
}

func (s *screen) fits() {
	s.t.Helper()
	lines := strings.Split(s.raw(), "\n")
	if len(lines) > s.h {
		s.t.Errorf("%d lines on a %d line terminal", len(lines), s.h)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > s.w {
			s.t.Errorf("line %d is %d columns on a %d column terminal: %q", i, w, s.w, ansi.Strip(l))
		}
	}
}

func spaced(s string) string { return strings.Join(strings.Split(strings.ToUpper(s), ""), " ") }

// showsFingerprint checks the one row that two people read: the three words
// in capitals, spaced or not, in the middle with nothing before them, and
// after a gap wider than the one between words the colour's name in lowercase,
// one column from the right edge.
func (s *screen) showsFingerprint(fp fingerprint.Fingerprint) {
	s.t.Helper()
	words := strings.ToUpper(strings.Join(fp.Words[:], " "))
	row := regexp.MustCompile(`(?m)^( +)(` + words + `|` + spaced(words) + `) {4,}` + fp.Colour.String() + ` $`)
	if m := row.FindStringSubmatch(s.text()); len(m) == 0 || len(m[0]) != s.w || len(m[1]) != (s.w-len(m[2]))/2 {
		s.t.Fatalf("%dx%d: no row with %q and then %q at the right edge:\n%s", s.w, s.h, words, fp.Colour, s.text())
	}
}

func lines(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString("\n")
	}
	return b.String()
}

func bytesOf(content string) fingerprint.Fingerprint {
	return fingerprint.Bytes(text.Load([]byte(content)))
}

func TestFirstScreenShowsTheBytesFingerprint(t *testing.T) {
	content := "hello\n"
	fp := bytesOf(content)
	s := open(t, content, 80, 24)
	s.contains("Step 1", "Whole file, exact bytes", spaced(strings.Join(fp.Words[:], " ")), "s same", "d different")
	s.showsFingerprint(fp)
	if strings.Contains(s.text(), "u undo") {
		t.Errorf("step 1 offers undo:\n%s", s.text())
	}
	var r, g, b int
	if _, err := fmt.Sscanf(fp.Colour.Hex(), "#%02x%02x%02x", &r, &g, &b); err != nil {
		t.Fatalf("colour %s: %v", fp.Colour.Hex(), err)
	}
	// A bold style starts with 1, any other with its first colour.
	painted := fmt.Sprintf(`[\d;]*48;2;%d;%d;%dm *`, r, g, b)
	for what, style := range map[string]string{
		"the words in bold":         `\x1b\[1;` + painted + spaced(strings.Join(fp.Words[:], " ")),
		"the name in normal weight": `\x1b\[[34]8;` + painted + fp.Colour.String(),
	} {
		if !regexp.MustCompile(style).MatchString(s.raw()) {
			t.Errorf("the block does not show %s on %s:\n%q", what, fp.Colour.Hex(), s.raw())
		}
	}
	s.contains("│ 1  hello", "(end of file)")
}

// "n = 1396" gives yellow TRANSFER PURCHASE FAVORITE, as long as a
// fingerprint gets. Spaced, its words leave no room for the name on a narrow
// terminal, so they print unspaced there and never touch it.
func TestTheLongestWordsNeverTouchTheName(t *testing.T) {
	content := "n = 1396\n"
	for w := minWidth; w <= 80; w++ {
		for _, h := range []int{minHeight, 24} {
			open(t, content, w, h).showsFingerprint(bytesOf(content))
		}
	}
	open(t, content, minWidth, minHeight).contains("TRANSFER PURCHASE FAVORITE")
	open(t, content, 80, 24).contains(spaced("TRANSFER PURCHASE FAVORITE"))
}

func TestEveryRoundBeforeARealignShowsTheLinesBehindTheFingerprint(t *testing.T) {
	s := open(t, lines(30), 80, 24)
	s.contains("│  1  line", "│ 14  line")
	s.press("d").contains("Every line", "│  1  line", "│ 14  line")
	s.press("d").contains("Lines 1 to 8", "│  1  line", "│  8  line", "   9  line")
	s.press("s").contains("Lines 1 to 16", "│  8  line", "│ 16  line", "  17  line", "  21  line")
	s.lacks("│  7  line")
}

func TestAFoundPlaceStaysMarkedInTheRoundsAfterIt(t *testing.T) {
	s := open(t, lines(30), 80, 24).press("d", "d", "d", "d", "d", "d", "j", "j", "j", "s")
	s.contains("Everything from line 4 on", "≠  2  line", "≠  3  line", "│  4  line", "│ 15  line")
	s.press("d").contains("Lines 4 to 11", "≠  3  line", "│  4  line", "│ 11  line", "  12  line")
}

func TestLinesOnlyTheOtherSideHasGetARowOfTheirOwn(t *testing.T) {
	extra := "+ the other side has extra lines here\n│  1  line"
	s := open(t, lines(30), 80, 24).press("d", "d", "d", "d", "d", "d", "s")
	s.contains("Every line", extra)
	s.press("s").contains("Before line 1, the other side has extra lines", "+ the other side has extra lines here\n   1  line")
}

func TestTheResultMarksEveryPlaceAndShowsTheSelectedOne(t *testing.T) {
	s := open(t, lines(30), 80, 24).press("d", "d", "d", "d", "d", "d", "j", "s", "d", "s", "d", "s", "s", "s", "j", "j", "s", "s")
	s.contains("› 1  Line 1", "  2  Lines 17 to 18", "≠  1  line", "   2  line")
	s.press("n").contains("› 2  Lines 17 to 18", "  16  line", "≠ 17  line", "≠ 18  line", "  19  line")
	s.lacks("≠  1  line")
}

func TestEveryRoundShowsFiveFileLinesOn60x16(t *testing.T) {
	file := regexp.MustCompile(`(?m)^[│▶≠ ] +\d+  line`)
	walks := map[string]struct {
		content string
		keys    []string
	}{
		"bytes":       {lines(30), nil},
		"rest":        {lines(30), []string{"d"}},
		"search":      {lines(30), []string{"d", "d"}},
		"realign":     {lines(30), []string{"d", "d", "d", "d", "d", "d", "j"}},
		"differs":     {lines(30), []string{"d", "d", "d", "d", "d", "d", "j", "s", "d", "s", "d", "s", "s", "s", "j", "j", "s", "s"}},
		"identical":   {lines(30), []string{"s"}},
		"format only": {strings.ReplaceAll(lines(30), "\n", "\r\n"), []string{"d", "s"}},
	}
	for name, walk := range walks {
		s := open(t, walk.content, 60, 16).press(walk.keys...)
		if n := len(file.FindAllString(s.text(), -1)); n < 5 {
			t.Errorf("%s shows %d file lines on 60x16:\n%s", name, n, s.text())
		}
	}
}

func TestSameOnTheFirstStepEndsIdentical(t *testing.T) {
	s := open(t, "hello\n", 80, 24).press("s")
	s.contains("Step 2", "I D E N T I C A L", "u undo", "q quit")
	if r := s.result(); r != "config.txt: identical on both machines\n" {
		t.Errorf("result = %q", r)
	}
	s.press("u").contains("Step 1", "Whole file, exact bytes")
}

func TestRealignMovesTheCursor(t *testing.T) {
	s := open(t, lines(30), 80, 24).press("d", "d", "d", "d", "d", "d")
	s.contains("Move to where both files agree again", "j/k move", "▶  1  line")
	s.press("j", "down")
	s.contains("≠  1  line", "≠  2  line", "▶  3  line", "│  4  line", "│  5  line", "   6  line")
	if strings.Contains(s.text(), "d different") {
		t.Errorf("realign offers d:\n%s", s.text())
	}
	s.press("end").contains("▶     (end of file)")
	s.press("s").contains(spaced("DIFFERENT"), "Lines 1 to 30", "n/p browse")
	if r := s.result(); r != "config.txt: differs in 1 place\n  Lines 1 to 30\n" {
		t.Errorf("result = %q", r)
	}
}

// words are the keys that type the three words of a cursor at index line.
func words(content string, line int) []string {
	fp := fingerprint.Window(text.Load([]byte(content)), line)
	return strings.Split(strings.Join(fp.Words[:], " "), "")
}

func TestTypingTheOtherScreensWordsMovesTheCursorThere(t *testing.T) {
	toRealign := []string{"d", "d", "d", "d", "d", "d"}
	var b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&b, "key%d\n", i+1)
	}
	content := b.String()
	other := words(content, 149)

	s := open(t, content, 60, 16).press(toRealign...).press("/")
	s.contains("The other screen's words: _", "Enter find  Esc cancel")
	step := "Step 7"
	s.press(other...).contains("The other screen's words: "+strings.Join(other, "")+"_", step)
	s.press("enter").contains("▶ 150  key150", "Both move j/k", step)
	s.press("s").contains("Everything from line 150 on", "Step 8")

	// The other screen shows capitals, and Shift can stay held for the space.
	s = open(t, content, 80, 24).press(toRealign...).press("/")
	s.press(typedWithShift(other)...).press("enter").contains("▶ 150  key150")
}

func typedWithShift(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = strings.ToUpper(k)
		if k == " " {
			out[i] = "shift+space"
		}
	}
	return out
}

func TestEnterSaysWhatIsWrongWithTheWords(t *testing.T) {
	s := open(t, lines(30), 60, 12).press("d", "d", "d", "d", "d", "d", "/")
	s.press(strings.Split("zoo wolf", "")...).press("enter").contains("Type three words: zoo wolf")
	s.press(strings.Split(" xzoo", "")...).press("enter").contains("gapdiff never shows this word: xzoo")
	s.press("backspace").contains("The other screen's words: zoo wolf xzo_")
}

func TestWordsThatNoPlaceShowsLeaveTheCursor(t *testing.T) {
	s := open(t, lines(30), 60, 16).press("d", "d", "d", "d", "d", "d", "j", "/")
	s.press(strings.Split("zoo wolf zoo", "")...).press("enter").contains("No match in this file: zoo wolf zoo", "▶  2  line")
	s.press("a").contains("The other screen's words: a_")
	s.press("esc").contains("Both move j/k", "▶  2  line")
	s.press("j").contains("▶  3  line")
}

func TestSlashDoesNothingOutsideRealign(t *testing.T) {
	open(t, lines(30), 80, 24).press("/").contains("Whole file, exact bytes").press("s").contains("Result")
}

func TestRealignKeepsTheFirstDifferingLineInViewOn60x16(t *testing.T) {
	s := open(t, lines(30), 60, 16).press("d", "d", "s", "d", "s", "d", "d")
	s.contains("▶ 13  line")
	s.press("j", "j", "j")
	s.contains("≠ 13  line", "≠ 15  line", "▶ 16  line", "│ 18  line")
	s.fits()
}

func TestFormatOnlyShowsFacts(t *testing.T) {
	s := open(t, "a\r\nb\r\n", 80, 24).press("d", "s")
	s.contains("S A M E", "Line endings     CRLF", "Final newline    yes", "Byte order mark  no", "Size             6 bytes")
	want := "config.txt: same lines, different format\n  Line endings     CRLF\n  Final newline    yes\n" +
		"  Byte order mark  no\n  Size             6 bytes\n  Lines            2\n"
	if r := s.result(); r != want {
		t.Errorf("result = %q, want %q", r, want)
	}
}

func TestControlBytesInTheFileAreShownNotSent(t *testing.T) {
	s := open(t, "\x1b[2J\x07\x00\x7fok\t\x9b\xe2\x80\xae \n", 80, 24).press("d", "d", "d", "d", "d", "d")
	s.contains(`^[[2J^G^@^?ok→   \x9B<U+202E>·`)
	raw := s.raw()
	for _, bad := range []string{"\x1b[2J", "\x07", "\x00", "\x7f", "\x9b", "\u202e"} {
		if strings.Contains(raw, bad) {
			t.Errorf("screen sends %q to the terminal", bad)
		}
	}
}

// The end of the line is off the screen, so the marks are the only sign that
// everything after the text is trailing space.
func TestTrailingSpacesAreMarkedOnALineTooLongForTheScreen(t *testing.T) {
	open(t, "key:"+strings.Repeat(" ", 2000)+"\n", 80, 24).contains("1  key:" + strings.Repeat("·", 40))
	open(t, "key:"+strings.Repeat(" ", 2000)+"value\n", 80, 24).lacks("·")
}

func TestFileNameReachesTitleAndResultWithoutControlBytes(t *testing.T) {
	m := tui.New("a\tb\x1b]0;x\x07.txt", text.Load([]byte("x\n")))
	next, _ := m.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	m, ok := next.(tui.Model)
	if !ok {
		t.Fatalf("Update returned a %T, want a tui.Model", next)
	}
	for what, got := range map[string]string{"title": m.View().WindowTitle, "result": m.Result()} {
		for _, bad := range []string{"\x1b", "\x07", "\t"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s %q contains %q", what, got, bad)
			}
		}
	}
	if want := "a→   b^[]0;x^G.txt: identical on both machines\n"; m.Result() != want {
		t.Errorf("result = %q, want %q", m.Result(), want)
	}
}

func TestEveryRoundFitsSmallTerminals(t *testing.T) {
	sizes := [][2]int{{60, 16}, {80, 24}, {120, 40}, {20, 5}}
	walks := map[string][]string{
		"bytes":   nil,
		"rest":    {"d"},
		"search":  {"d", "d"},
		"realign": {"d", "d", "d", "d", "d", "d", "j", "j"},
		"differs": {"d", "d", "d", "d", "d", "d", "j", "s", "d", "d", "d", "d", "d", "d", "j", "s", "d", "d", "d", "d", "d", "j", "s"},
		"help":    {"d", "d", "d", "d", "d", "d", "?"},
	}
	for name, keys := range walks {
		for _, size := range sizes {
			s := open(t, lines(200)+strings.Repeat("long ", 100)+"\n", size[0], size[1]).press(keys...)
			s.fits()
			if size[1] >= 16 && !strings.Contains(s.text(), "q quit") {
				t.Errorf("%s at %v hides the footer:\n%s", name, size, s.text())
			}
		}
	}
}

func TestTheFirstScreenStartsNoCommand(t *testing.T) {
	if cmd := tui.New("config.txt", text.Load([]byte("hello\n"))).Init(); cmd != nil {
		t.Errorf("Init returned a command, want none")
	}
}

func TestTheHeaderGivesTheSizeInBytesKilobytesOrMegabytes(t *testing.T) {
	for size, want := range map[int]string{
		6:         "1 line, 6 bytes",
		1_500:     "1 line, 1.5 kB",
		2_500_000: "1 line, 2.5 MB",
	} {
		s := open(t, strings.Repeat("x", size-1)+"\n", 80, 24)
		s.contains("gapdiff  config.txt  " + want)
	}
}

// Lines only the other side has, found after line 15, are named by the line
// they follow.
func TestExtraLinesOnTheOtherSideAreNamedByTheLineTheyFollow(t *testing.T) {
	s := open(t, lines(30), 80, 24).press("d", "d", "s", "d", "s", "s", "s")
	s.contains("Move to where both files agree again", "▶ 16  line")
	s.press("s").contains("Everything from line 16 on")
	s.press("s").contains("› 1  After line 15, the other side has extra lines")
	if r := s.result(); r != "config.txt: differs in 1 place\n  After line 15, the other side has extra lines\n" {
		t.Errorf("result = %q", r)
	}
}

func TestQAndCtrlCQuit(t *testing.T) {
	for name, key := range map[string]tea.KeyPressMsg{
		"q":      {Text: "q", Code: 'q'},
		"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	} {
		_, cmd := tui.New("config.txt", text.Load([]byte("hello\n"))).Update(key)
		if cmd == nil {
			t.Errorf("%s returned no command, want quit", name)
			continue
		}
		if msg, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s returned a command that sends %T, want tea.QuitMsg", name, msg)
		}
	}
}

// countedReads is a file in memory that counts the bytes read from it.
type countedReads struct {
	*bytes.Reader
	read atomic.Int64
}

func (c *countedReads) ReadAt(p []byte, at int64) (int, error) {
	n, err := c.Reader.ReadAt(p, at)
	c.read.Add(int64(n))
	return n, err
}

// Drawing used to build one row for every line of the file and then show a
// screenful of them. Drawing a large file must cost about what drawing a
// small one costs, at every kind of step. Both files are longer than a chunk,
// the least that gapdiff reads at once.
func TestDrawingDoesNotVisitEveryLine(t *testing.T) {
	const chunk = 256 << 10
	counted := func(content string) (*screen, *countedReads) {
		file := &countedReads{Reader: bytes.NewReader([]byte(content))}
		doc, err := text.Open(file, int64(len(content)))
		if err != nil {
			t.Fatal(err)
		}
		return show(t, doc, 80, 24), file
	}
	drawBytes := func(s *screen) uint64 {
		const draws = 20
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range draws {
			s.raw()
		}
		runtime.ReadMemStats(&after)
		return (after.TotalAlloc - before.TotalAlloc) / draws
	}
	small, _ := counted(strings.Repeat("x", chunk) + "\n" + lines(200))
	large, file := counted(strings.Repeat("x", chunk) + "\n" + lines(200_000))
	for _, step := range []struct {
		name string
		keys []string
	}{
		{"bytes", nil},
		{"rest", []string{"d"}},
		{"search", []string{"d"}},
		{"realign", []string{"d", "d", "d", "d", "j", "j"}},
		{"rest after a place", []string{"s"}},
		{"result", []string{"s"}},
	} {
		small.press(step.keys...)
		large.press(step.keys...)
		large.contains(map[string]string{
			"bytes": "Step 1 ", "rest": "Step 2 ", "search": "Step 3 ", "realign": "Step 7 ",
			"rest after a place": "Step 8 ", "result": "This file differs in 1 place",
		}[step.name])
		a, b := drawBytes(small), drawBytes(large)
		if b > 2*a+64<<10 {
			t.Errorf("%s: drawing 200000 lines allocates %d bytes, drawing 200 lines %d", step.name, b, a)
		}
		before := file.read.Load()
		large.raw()
		if read := file.read.Load() - before; read > 4*chunk {
			t.Errorf("%s: drawing reads %d bytes of the file, want at most 4 chunks", step.name, read)
		}
	}
}

// Drawing a screen of long lines must find the end of each line once, not once
// for every row below it.
func BenchmarkDrawLongLines(b *testing.B) {
	line := strings.Repeat("x", 1_000_000) + "\n"
	var m tea.Model = tui.New("config.txt", text.Load([]byte(strings.Repeat(line, 64))))
	for range 6 {
		m, _ = m.Update(keyPress("d"))
	}
	for _, k := range []string{"d", "d", "G"} {
		m, _ = m.Update(keyPress(k))
	}
	for b.Loop() {
		_ = m.View()
	}
}

func BenchmarkKeyAndDraw(b *testing.B) {
	m := tea.Model(tui.New("config.txt", text.Load([]byte(lines(1_000_000)))))
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	b.ReportAllocs()
	for b.Loop() {
		m, _ = m.Update(keyPress("?"))
		_ = m.View().Content
	}
}
