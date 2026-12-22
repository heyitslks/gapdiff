// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// Property, guarding 3402845 (#21), which made pane work out the rows in
// view in place of building a row for every line: for any file of up to 40
// lines, any places that differ or where the other side has extra lines,
// any marked range, start line, focus line, width and height, the pane
// shows the rows that plainPane cuts out of the full list of rows.
func TestPropertyPaneShowsTheRowsOfThePlainLayout(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 0x3402845)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	words := []string{
		"", "a", "key: value", strings.Repeat("long ", 30), "\x1b[2J", "tab\there", "blanks \t  ",
		strings.Repeat("\u00e9", 300), strings.Repeat("x", 100) + strings.Repeat(" ", 500), strings.Repeat(" ", 500) + "x",
	}
	const cases = 3000
	for c := range cases {
		n := rng.IntN(41)
		lines := make([][]byte, n)
		var raw bytes.Buffer
		for i := range lines {
			lines[i] = []byte(words[rng.IntN(len(words))])
			raw.Write(append(lines[i], '\n'))
		}
		m := New("config.txt", text.Load(raw.Bytes()))
		randomHunk := func(longest int) session.Hunk {
			start := rng.IntN(n + 1)
			return session.Hunk{Start: start, End: min(start+rng.IntN(longest+1), n)}
		}
		var differ []session.Hunk
		for range rng.IntN(6) {
			differ = append(differ, randomHunk(rng.IntN(2)*3))
		}
		v := fileView{
			covered: randomHunk(8),
			cursor:  rng.IntN(2) == 0,
			differ:  differ,
			top:     rng.IntN(n+11) - 5,
			focus:   rng.IntN(n+6) - 2,
		}
		w, rows := 1+rng.IntN(60), rng.IntN(n+7)
		if got, want := m.pane(v, w, rows), plainPane(m, lines, v, w, rows); !slices.Equal(got, want) {
			t.Fatalf("case %d: %d lines, %+v, width %d, %d rows:\ngot\n%s\nwant\n%s",
				c, n, v, w, rows, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
