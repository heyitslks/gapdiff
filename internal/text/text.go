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
	BOM          bool
	Bytes        int
	Lines        int
}

// Document is a file split into normalised lines. Lines alias Raw.
type Document struct {
	Raw   []byte
	Lines [][]byte
	Facts Facts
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
	for rest := body; len(rest) > 0; {
		line, after, terminated := bytes.Cut(rest, []byte{'\n'})
		if terminated {
			if bytes.HasSuffix(line, []byte{'\r'}) {
				crlf++
			} else {
				lf++
			}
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

	return Document{
		Raw:   raw,
		Lines: lines,
		Facts: Facts{
			LineEnding:   ending,
			FinalNewline: bytes.HasSuffix(body, []byte{'\n'}),
			BOM:          hasBOM,
			Bytes:        len(raw),
			Lines:        len(lines),
		},
	}
}
