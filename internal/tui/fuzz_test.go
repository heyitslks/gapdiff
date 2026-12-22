// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/text"
	"github.com/heyitslks/gapdiff/internal/tui"
)

var fuzzKeys = []string{"s", "d", "u", "j", "k", "n", "p", "g", "G", "?", "q", "up", "down", "home", "end", "pgup", "pgdown", "x", "enter", "esc", "/", "backspace"}

// Every escape sequence the styles in view.go produce is SGR.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func FuzzScreen(f *testing.F) {
	for _, k := range fuzzKeys {
		if got := keyPress(k).String(); got != k {
			f.Fatalf("key %q reaches the model as %q", k, got)
		}
	}
	d6 := []string{"d", "d", "d", "d", "d", "d"}
	differs := []string{"d", "d", "d", "d", "d", "d", "j", "s", "d", "s", "d", "s", "s", "s", "j", "j", "s", "s", "n", "p", "n"}
	for _, seed := range []struct {
		content, name string
		keys          []string
		w, h          uint8
	}{
		{"hello\n", "config.txt", []string{"s", "u"}, 80, 24},
		{"", "empty", []string{"d", "d", "s"}, 80, 24},
		{"\x1b[2J\x07\x00ok\t\x9b\xe2\x80\xae \n", "config.txt", d6, 80, 24},
		{"x\n", "a\tb\x1b]0;x\x07.txt", []string{"s"}, 80, 24},
		{"x\n", "\u202e\u2028\u0085\xff", []string{"d", "d", "d", "d", "d", "d", "s"}, 20, 5},
		{"a\r\nb\r\n", "config.txt", []string{"d", "s"}, 80, 24},
		{"\xEF\xBB\xBFa\r\nb\nc\rd\r", "config.txt", d6, 60, 16},
		{"\xff\xfe\n\xc3\n", "config.txt", d6, 60, 16},
		{lines(30), "config.txt", differs, 80, 24},
		{lines(30), "config.txt", slices.Concat(d6, []string{"j", "pgdown", "pgup", "G", "g", "down", "up", "end", "home", "?", "?", "s", "u"}), 60, 16},
		{lines(30), "config.txt", slices.Concat(d6, []string{"/", "s", "d", "backspace", "x", "enter", "esc", "j", "/", "q", "enter"}), 60, 12},
		{lines(200) + strings.Repeat("long ", 100) + "\n", strings.Repeat("name", 100), slices.Concat(d6, []string{"G", "?"}), 20, 5},
		{lines(200) + strings.Repeat("long ", 100) + "\n", "config.txt", slices.Concat(d6, []string{"x", "enter", "esc", "q", "j", "s"}), 200, 60},
	} {
		presses := make([]byte, len(seed.keys))
		for i, k := range seed.keys {
			presses[i] = byte(slices.Index(fuzzKeys, k)) //nolint:gosec // G115: fuzzKeys has 22 keys, so every index fits in a byte.
		}
		f.Add([]byte(seed.content), seed.name, presses, seed.w-1, seed.h-1)
	}
	f.Fuzz(func(t *testing.T, content []byte, name string, presses []byte, width, height uint8) {
		// Each key renders the screen twice. These caps keep an input under
		// about 30 ms and still reach truncated lines, long names and paging.
		if len(content) > 4<<10 || len(name) > 1<<10 || len(presses) > 64 {
			t.Skip("too large")
		}
		w, h := 1+int(width)%200, 1+int(height)%60
		s := &screen{t: t, m: tui.New(name, text.Load(content)), w: w, h: h}
		s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		s.sendsOnlyText()
		for _, b := range presses {
			s.press(fuzzKeys[int(b)%len(fuzzKeys)])
			s.sendsOnlyText()
		}
	})
}

// sendsOnlyText checks what reaches the terminal: the screen, the window
// title and the printed result hold no control or format character, so no
// byte of the file or its name can move the cursor, ring the bell, retitle
// the window or reorder the text around it.
func (s *screen) sendsOnlyText() {
	s.t.Helper()
	v := s.m.View()
	printable(s.t, "screen", sgr.ReplaceAllString(v.Content, ""), true)
	printable(s.t, "title", v.WindowTitle, false)
	printable(s.t, "result", s.result(), true)
	s.fits()
}

func printable(t *testing.T, what, got string, newlines bool) {
	t.Helper()
	if !utf8.ValidString(got) {
		t.Fatalf("%s is not valid UTF-8: %q", what, got)
	}
	for _, r := range got {
		if r == '\n' && newlines {
			continue
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			t.Fatalf("%s sends %U to the terminal: %q", what, r, got)
		}
	}
}
