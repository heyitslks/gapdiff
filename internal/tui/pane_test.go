// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// plainPane lays out every row of the file and then cuts the pane out of
// them. It is the definition that pane must agree with.
func plainPane(m Model, lines [][]byte, v fileView, w, rows int) []string {
	type row struct {
		line  int
		extra bool
	}
	var all []row
	top, focus := 0, 0
	for i := 0; i <= len(lines); i++ {
		if i == max(v.top, 0) {
			top = len(all)
		}
		if slices.Contains(v.differ, session.Hunk{Start: i, End: i}) {
			all = append(all, row{i, true})
		}
		if i == v.focus {
			focus = len(all)
		}
		all = append(all, row{line: i})
	}
	top = max(0, min(max(top, focus-rows+1), len(all)-rows))

	var out []string
	for _, r := range all[top:min(top+max(rows, 0), len(all))] {
		if r.extra {
			out = append(out, differs.Render("+ the other side has extra lines here"))
			continue
		}
		var head text.Head
		if r.line < len(lines) {
			l := lines[r.line]
			head = text.Head{Text: l, Blank: len(bytes.TrimRight(l, " \t"))}
		}
		out = append(out, m.lineRow(v.mark(r.line), r.line, head, inside(v.covered, r.line), w))
	}
	return out
}

func TestPaneShowsTheRowsOfThePlainLayout(t *testing.T) {
	const maxLines = 4
	checked := 0
	for n := range maxLines + 1 {
		m := New("config.txt", text.Load([]byte(strings.Repeat("line\n", n))))
		lines := slices.Repeat([][]byte{[]byte("line")}, n)
		// Every set of places where the other side has extra lines, with one
		// of them listed twice and one range of lines that differ.
		for set := range 1 << (n + 1) {
			differ := []session.Hunk{{Start: 0, End: min(1, n)}}
			for at := range n + 1 {
				if set&(1<<at) != 0 {
					differ = append(differ, session.Hunk{Start: at, End: at})
				}
			}
			differ = append(differ, differ[len(differ)-1])
			for top := -3; top <= n+2; top++ {
				for focus := -1; focus <= n+2; focus++ {
					for rows := range n + 4 {
						v := fileView{differ: differ, top: top, focus: focus}
						got, want := m.pane(v, 40, rows), plainPane(m, lines, v, 40, rows)
						checked++
						if !slices.Equal(got, want) {
							t.Fatalf("%d lines, extra rows %b, top %d, focus %d, %d rows:\ngot\n%s\nwant\n%s",
								n, set, top, focus, rows, strings.Join(got, "\n"), strings.Join(want, "\n"))
						}
					}
				}
			}
		}
	}
	t.Logf("%d panes agree", checked)
}
