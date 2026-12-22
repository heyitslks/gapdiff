// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package text loads a file as the lines gapdiff compares, and records the
// format facts that the line comparison ignores.
package text

import (
	"bytes"
	"fmt"
	"iter"
)

// LineEnding is the line break a file's lines end in.
type LineEnding int

// NoLineEnding means no line ends in a line break, and Mixed means some end
// in LF and some in CRLF.
const (
	NoLineEnding LineEnding = iota
	LF
	CRLF
	Mixed
)

func (e LineEnding) String() string {
	switch e {
	case LF:
		return "LF"
	case CRLF:
		return "CRLF"
	case Mixed:
		return "mixed LF and CRLF"
	default:
		return "none"
	}
}

// Facts describe a file's format and size, the things a line comparison
// ignores.
type Facts struct {
	LineEnding   LineEnding
	FinalNewline bool
	// LoneCR says that the last line has no LF and ends in a CR. Load
	// strips that CR like the CR of a CRLF.
	LoneCR bool
	BOM    bool
	Bytes  int
	Lines  int
}

// Span is a half-open range of line indexes.
type Span struct {
	Start, End int
}

// Lines are the lines of a file, without their line breaks. They alias the
// file. A slice for each line would need 24 bytes per line, many times the
// size of a file of short lines, so Lines keeps one byte per line and the
// place of every 64th line.
type Lines struct {
	body []byte
	// sizes holds the size of each line with its line break, or longLine for
	// a line of that size or more.
	sizes []uint8
	// marks[i] is the offset in body of line i*markEvery.
	marks []int
}

const (
	longLine  = 255
	markEvery = 64
)

// Len is the number of lines.
func (l Lines) Len() int { return len(l.sizes) }

// At is line i.
func (l Lines) At(i int) []byte {
	var at []byte
	for line := range l.Range(i, i+1) {
		at = line
	}
	return at
}

// Range yields the half-open range of lines between two line indexes. Like a
// slice expression, it panics on a range outside the file.
func (l Lines) Range(from, to int) iter.Seq[[]byte] {
	if from < 0 || from > to || to > l.Len() {
		panic(fmt.Sprintf("text: lines %d to %d of %d", from, to, l.Len()))
	}
	return func(yield func([]byte) bool) {
		if from == to {
			return
		}
		rest := l.body[l.marks[from/markEvery]:]
		for i := from - from%markEvery; i < to; i++ {
			size := int(l.sizes[i])
			if size == longLine {
				size = lineSize(rest)
			}
			line := bytes.TrimSuffix(rest[:size], []byte{'\n'})
			if i >= from && !yield(bytes.TrimSuffix(line, []byte{'\r'})) {
				return
			}
			rest = rest[size:]
		}
	}
}

// lineSize is the size of the first line of rest with its LF, if it has one.
func lineSize(rest []byte) int {
	if i := bytes.IndexByte(rest, '\n'); i >= 0 {
		return i + 1
	}
	return len(rest)
}

// Document is a file split into normalised lines. Lines alias Raw.
type Document struct {
	Raw   []byte
	Lines Lines
	Facts Facts
	// CRLF holds the lines that end in CRLF, in order, when the line ending
	// is Mixed. The lines, the facts and CRLF together determine Raw, so two
	// files with the same lines and different bytes differ in one of them.
	CRLF []Span
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Load splits raw on LF, strips a leading UTF-8 BOM and one trailing CR per
// line, and does not create an empty last line for a final newline.
func Load(raw []byte) *Document {
	body, hasBOM := bytes.CutPrefix(raw, utf8BOM)
	lines := Lines{body: body}
	if len(body) > 0 {
		// Counting the lines first sizes each slice once. Growing them line
		// by line allocates several times their final size on a large file.
		n := bytes.Count(body, []byte{'\n'}) + 1
		lines.sizes = make([]uint8, 0, n)
		lines.marks = make([]int, 0, n/markEvery+1)
	}
	var lf, crlf int
	// run is the run of CRLF lines being read. It goes into crlfLines only
	// when an LF line or the end of a mixed file closes it, so a file with
	// one kind of line ending allocates nothing here.
	var crlfLines []Span
	var run Span
	loneCR := false
	for rest := body; len(rest) > 0; {
		n, size := lines.Len(), lineSize(rest)
		line, terminated := bytes.CutSuffix(rest[:size], []byte{'\n'})
		switch cr := bytes.HasSuffix(line, []byte{'\r'}); {
		case terminated && cr:
			crlf++
			if run.End == run.Start {
				run.Start = n
			}
			run.End = n + 1
		case terminated:
			lf++
			if run.End > run.Start {
				crlfLines = append(crlfLines, run)
				run = Span{}
			}
		case cr:
			loneCR = true
		}
		if n%markEvery == 0 {
			lines.marks = append(lines.marks, len(body)-len(rest))
		}
		lines.sizes = append(lines.sizes, uint8(min(size, longLine))) //nolint:gosec // G115: longLine fits.
		rest = rest[size:]
	}

	ending := NoLineEnding
	switch {
	case lf > 0 && crlf > 0:
		ending = Mixed
	case crlf > 0:
		ending = CRLF
	case lf > 0:
		ending = LF
	}

	if ending == Mixed && run.End > run.Start {
		crlfLines = append(crlfLines, run)
	}

	return &Document{
		Raw:   raw,
		Lines: lines,
		CRLF:  crlfLines,
		Facts: Facts{
			LineEnding:   ending,
			FinalNewline: bytes.HasSuffix(body, []byte{'\n'}),
			LoneCR:       loneCR,
			BOM:          hasBOM,
			Bytes:        len(raw),
			Lines:        lines.Len(),
		},
	}
}
