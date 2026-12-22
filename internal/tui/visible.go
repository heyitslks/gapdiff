// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heyitslks/gapdiff/internal/text"
)

// visible is b as text that is safe to send to a terminal of w columns.
func visible(b []byte, w int) string {
	return visibleHead(text.Head{Text: b, Blank: len(bytes.TrimRight(b, " \t"))}, w)
}

// headSize is how much of a line visibleHead needs for w columns. The last
// byte is not drawn. It says that the line goes on.
func headSize(w int) int { return 4*w + 16 + 1 }

// visibleHead is visible for a line of the file.
func visibleHead(head text.Head, w int) string {
	b, limit := head.Text, headSize(w)-1
	cut := len(b) > limit
	if cut {
		// Cut between two characters. A character cut in half would show as
		// invalid bytes that the file does not hold.
		end := limit
		for end > limit-utf8.UTFMax && !utf8.RuneStart(b[end]) {
			end--
		}
		if !utf8.RuneStart(b[end]) {
			end = limit
		}
		b = b[:end]
	}
	var sb strings.Builder
	mark := func(s string) { sb.WriteString(special.Render(s)) }
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			mark(fmt.Sprintf(`\x%02X`, b[i]))
		case r == '\t':
			mark("→")
			sb.WriteString("   ")
		case r == ' ' && i >= head.Blank:
			mark("·")
		case r < 0x20:
			mark("^" + string(r+'@'))
		case r == 0x7F:
			mark("^?")
		case unicode.IsControl(r) || unicode.In(r, invisible...) || (r != ' ' && unicode.Is(unicode.Zs, r)):
			mark(fmt.Sprintf("<U+%04X>", r))
		default:
			sb.Write(b[i : i+size])
		}
		i += size
	}
	if cut {
		// Wide characters push the cut off the screen. Characters with no
		// width do not, and the mark says that the line goes on.
		mark("…")
	}
	return sb.String()
}

// invisible are the characters that draw nothing: format characters, line
// and paragraph separators, and the ones Unicode tells a renderer to ignore,
// such as variation selectors and fillers. Two lines that differ only in one
// of them would look the same.
var invisible = []*unicode.RangeTable{
	unicode.Cf, unicode.Zl, unicode.Zp,
	unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector,
}
