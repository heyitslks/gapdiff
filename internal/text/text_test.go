// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/text"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		lines []string
		facts text.Facts
	}{
		{
			name:  "empty file",
			raw:   "",
			lines: nil,
			facts: text.Facts{},
		},
		{
			name:  "LF with final newline",
			raw:   "a\nb\n",
			lines: []string{"a", "b"},
			facts: text.Facts{LineEnding: text.LF, FinalNewline: true, Bytes: 4, Lines: 2},
		},
		{
			name:  "no final newline",
			raw:   "a\nb",
			lines: []string{"a", "b"},
			facts: text.Facts{LineEnding: text.LF, Bytes: 3, Lines: 2},
		},
		{
			name:  "single line without newline",
			raw:   "a",
			lines: []string{"a"},
			facts: text.Facts{Bytes: 1, Lines: 1},
		},
		{
			name:  "CRLF",
			raw:   "a\r\nb\r\n",
			lines: []string{"a", "b"},
			facts: text.Facts{LineEnding: text.CRLF, FinalNewline: true, Bytes: 6, Lines: 2},
		},
		{
			name:  "mixed endings",
			raw:   "a\r\nb\n",
			lines: []string{"a", "b"},
			facts: text.Facts{LineEnding: text.Mixed, FinalNewline: true, Bytes: 5, Lines: 2},
		},
		{
			name:  "only one CR is stripped",
			raw:   "a\r\r\n",
			lines: []string{"a\r"},
			facts: text.Facts{LineEnding: text.CRLF, FinalNewline: true, Bytes: 4, Lines: 1},
		},
		{
			name:  "BOM is stripped",
			raw:   "\xEF\xBB\xBFa\n",
			lines: []string{"a"},
			facts: text.Facts{LineEnding: text.LF, FinalNewline: true, BOM: true, Bytes: 5, Lines: 1},
		},
		{
			name:  "blank lines are kept",
			raw:   "\n\na\n\n",
			lines: []string{"", "", "a", ""},
			facts: text.Facts{LineEnding: text.LF, FinalNewline: true, Bytes: 5, Lines: 4},
		},
		{
			name:  "trailing whitespace is kept",
			raw:   "a \t\n",
			lines: []string{"a \t"},
			facts: text.Facts{LineEnding: text.LF, FinalNewline: true, Bytes: 4, Lines: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := text.Load([]byte(tt.raw))
			var got []string
			for l := range doc.Lines.Range(0, doc.Lines.Len()) {
				got = append(got, string(l))
			}
			if !reflect.DeepEqual(got, tt.lines) {
				t.Errorf("lines = %q, want %q", got, tt.lines)
			}
			if doc.Facts != tt.facts {
				t.Errorf("facts = %+v, want %+v", doc.Facts, tt.facts)
			}
			if string(doc.Raw) != tt.raw {
				t.Errorf("raw = %q, want %q", doc.Raw, tt.raw)
			}
		})
	}
}

// The format facts name the line ending a file uses.
func TestLineEndingNames(t *testing.T) {
	for raw, want := range map[string]string{
		"a":        "none",
		"a\nb":     "LF",
		"a\r\nb":   "CRLF",
		"a\r\nb\n": "mixed LF and CRLF",
	} {
		if got := text.Load([]byte(raw)).Facts.LineEnding.String(); got != want {
			t.Errorf("line ending of %q is named %q, want %q", raw, got, want)
		}
	}
}

// Load used to grow its index as it found the lines, which allocated
// several times the final size on a large file.
func TestLoadAllocatesTheIndexOnce(t *testing.T) {
	for _, raw := range []string{
		strings.Repeat("a line\n", 100_000),
		strings.Repeat("a line\r\n", 100_000) + "no final newline",
	} {
		b := []byte(raw)
		if got := testing.AllocsPerRun(10, func() { text.Load(b) }); got > 3 {
			t.Errorf("Load of %d lines allocates %v times, want at most 3", strings.Count(raw, "\n"), got)
		}
	}
}

func BenchmarkLoad(b *testing.B) {
	raw := []byte(strings.Repeat("service.123.option = some value of ordinary length\n", 1_000_000))
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for b.Loop() {
		text.Load(raw)
	}
}

// Lines finds a line from the nearest mark before it, and stores the size of
// a line in one byte. Every range must still hold the lines that a plain
// split gives, for sizes around the largest that fits and for ranges on both
// sides of a mark.
func TestRangeMatchesAPlainSplit(t *testing.T) {
	var want []string
	for i := range 200 {
		n := i % 5
		if i%3 == 0 {
			n = 250 + i%9
		}
		want = append(want, strings.Repeat(string(rune('a'+i%26)), n))
	}
	for _, end := range []string{"\n", "\r\n"} {
		for _, last := range []string{"", end} {
			lines := text.Load([]byte("\xEF\xBB\xBF" + strings.Join(want, end) + last)).Lines
			if lines.Len() != len(want) {
				t.Fatalf("%d lines, want %d", lines.Len(), len(want))
			}
			for from := 0; from <= len(want); from++ {
				for to := from; to <= len(want); to++ {
					i := from
					for l := range lines.Range(from, to) {
						if string(l) != want[i] {
							t.Fatalf("break %q: line %d of Range(%d, %d) = %q, want %q", end, i, from, to, l, want[i])
						}
						i++
					}
					if i != to {
						t.Fatalf("Range(%d, %d) yields %d lines", from, to, i-from)
					}
				}
			}
		}
	}
}

func TestRangeOutsideTheFilePanics(t *testing.T) {
	lines := text.Load([]byte("a\nb\n")).Lines
	for _, r := range [][2]int{{-1, 1}, {1, 0}, {0, 3}, {3, 3}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Range(%d, %d) of 2 lines does not panic", r[0], r[1])
				}
			}()
			lines.Range(r[0], r[1])
		}()
	}
}

// A slice for each line took 24 times the size of a file of empty lines.
func TestLoadNeedsLittleMemoryPerLine(t *testing.T) {
	raw := []byte(strings.Repeat("\n", 1_000_000))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	text.Load(raw)
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 1_500_000 {
		t.Errorf("Load of 1,000,000 empty lines allocates %d bytes, want at most 1,500,000", got)
	}
}
