// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/heyitslks/gapdiff/internal/text"
)

// randomFile is a short file that is mostly format: letters, CR, LF and
// the three bytes of the BOM, in any order.
func randomFile(r *rand.Rand) []byte {
	parts := []string{"a", "b", "\n", "\n", "\r\n", "\r", "\xEF\xBB\xBF"}
	var raw []byte
	for range r.IntN(12) {
		raw = append(raw, parts[r.IntN(len(parts))]...)
	}
	return raw
}

// rebuild writes a file back from what Load keeps of it.
func rebuild(doc *text.Document) []byte {
	var raw []byte
	if doc.Facts.BOM {
		raw = append(raw, 0xEF, 0xBB, 0xBF)
	}
	crlf := map[int]bool{}
	for _, s := range doc.CRLF {
		for i := s.Start; i < s.End; i++ {
			crlf[i] = true
		}
	}
	lines := slices.Collect(doc.Lines.Range(0, doc.Lines.Len()))
	for i, line := range lines {
		raw = append(raw, line...)
		switch last := i == len(lines)-1; {
		case last && doc.Facts.LoneCR:
			raw = append(raw, '\r')
		case last && !doc.Facts.FinalNewline:
		case doc.Facts.LineEnding == text.CRLF || crlf[i]:
			raw = append(raw, '\r', '\n')
		default:
			raw = append(raw, '\n')
		}
	}
	return raw
}

// The lines, the format facts and the list of CRLF lines determine the
// bytes of a file. So two files with the same lines and different bytes,
// the result "same lines, different format", always differ in a fact that
// the result shows. Before the fix, "\n\r\n" and "\r\n\n" had the same
// facts, and so had "a\r" and "a" apart from their size.
func TestPropertyLinesAndFactsDetermineTheBytes(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	for range 200_000 {
		raw := randomFile(r)
		doc := text.Load(raw)
		if got := rebuild(doc); !bytes.Equal(got, raw) {
			t.Fatalf("%q loads as lines %q, facts %+v, CRLF lines %v, which rebuild to %q", raw, slices.Collect(doc.Lines.Range(0, doc.Lines.Len())), doc.Facts, doc.CRLF, got)
		}
		for i, s := range doc.CRLF {
			if s.Start >= s.End || s.End > doc.Lines.Len() || (i > 0 && s.Start <= doc.CRLF[i-1].End) {
				t.Fatalf("%q: CRLF lines %v are not separate ranges in order", raw, doc.CRLF)
			}
		}
		if (len(doc.CRLF) > 0) != (doc.Facts.LineEnding == text.Mixed) {
			t.Fatalf("%q: CRLF lines %v with line ending %v", raw, doc.CRLF, doc.Facts.LineEnding)
		}
	}
}
