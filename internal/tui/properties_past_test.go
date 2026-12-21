// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/text"
	"github.com/heyitslks/gapdiff/internal/tui"
)

// Property, guarding a265ccd (#9), where the result screen of a one or two
// line file that differs only in format panicked in pane on a terminal 6 to
// 9 rows high: for any file of up to 3 short lines in any format, any
// terminal from 1x1 to 100x30 and any 12 keys, every screen draws without a
// panic, sends only text and fits the terminal.
func TestPropertyEveryScreenOfASmallFileDrawsAndFits(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 0xa265ccd)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	lineText := []string{"", "a", "key: value", strings.Repeat("long ", 30), "\x1b[2J\x07"}
	endings := []string{"\n", "\r\n", "\r", ""}
	// s and d decide each round, so they come up most often.
	keys := append([]string{"s", "d", "s", "d", "s", "d", "s", "d"}, fuzzKeys...)
	for c := range 500 {
		var content strings.Builder
		if rng.IntN(4) == 0 {
			content.WriteString("\xEF\xBB\xBF")
		}
		for range rng.IntN(4) {
			content.WriteString(lineText[rng.IntN(len(lineText))])
			content.WriteString(endings[rng.IntN(len(endings))])
		}
		w, h := 1+rng.IntN(100), 1+rng.IntN(30)
		pressed := make([]string, 12)
		for i := range pressed {
			pressed[i] = keys[rng.IntN(len(keys))]
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("case %d: %q on %dx%d after keys %q: panic: %v", c, content.String(), w, h, pressed, r)
				}
			}()
			s := &screen{t: t, m: tui.New("config.txt", text.Load([]byte(content.String()))), w: w, h: h}
			s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			s.sendsOnlyText()
			for _, k := range pressed {
				s.press(k)
				s.sendsOnlyText()
			}
		}()
		if t.Failed() {
			t.Fatalf("case %d: %q on %dx%d after keys %q", c, content.String(), w, h, pressed)
		}
	}
}
