// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package text loads a file as the lines gapdiff compares, and records the
// format facts that the line comparison ignores.
package text

import "bytes"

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

// Document is a file split into normalised lines. Lines alias Raw.
type Document struct {
	Raw   []byte
	Lines [][]byte
	Facts Facts
	// CRLF holds the lines that end in CRLF, in order, when the line ending
	// is Mixed. The lines, the facts and CRLF together determine Raw, so two
	// files with the same lines and different bytes differ in one of them.
	CRLF []Span
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Load splits raw on LF, strips a leading UTF-8 BOM and one trailing CR per
// line, and does not create an empty last line for a final newline.
func Load(raw []byte) Document {
	body, hasBOM := bytes.CutPrefix(raw, utf8BOM)
	// Counting the lines first sizes the slice once. Growing it line by line
	// allocates several times its final size on a large file.
	var lines [][]byte
	if n := bytes.Count(body, []byte{'\n'}); n > 0 || len(body) > 0 {
		lines = make([][]byte, 0, n+1)
	}
	var lf, crlf int
	// run is the run of CRLF lines being read. It goes into crlfLines only
	// when an LF line or the end of a mixed file closes it, so a file with
	// one kind of line ending allocates nothing here.
	var crlfLines []Span
	var run Span
	loneCR := false
	for rest := body; len(rest) > 0; {
		line, after, terminated := bytes.Cut(rest, []byte{'\n'})
		switch cr := bytes.HasSuffix(line, []byte{'\r'}); {
		case terminated && cr:
			crlf++
			if run.End == run.Start {
				run.Start = len(lines)
			}
			run.End = len(lines) + 1
		case terminated:
			lf++
			if run.End > run.Start {
				crlfLines = append(crlfLines, run)
				run = Span{}
			}
		case cr:
			loneCR = true
		}
		lines = append(lines, bytes.TrimSuffix(line, []byte{'\r'}))
		rest = after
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

	return Document{
		Raw:   raw,
		Lines: lines,
		CRLF:  crlfLines,
		Facts: Facts{
			LineEnding:   ending,
			FinalNewline: bytes.HasSuffix(body, []byte{'\n'}),
			LoneCR:       loneCR,
			BOM:          hasBOM,
			Bytes:        len(raw),
			Lines:        len(lines),
		},
	}
}
