// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func visible(b []byte, w int) string {
	limit := 4*w + 16
	trailing := len(bytes.TrimRight(b, " \t"))
	if len(b) > limit {
		b, trailing = b[:limit], limit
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
		case r == ' ' && i >= trailing:
			mark("·")
		case r < 0x20:
			mark("^" + string(r+'@'))
		case r == 0x7F:
			mark("^?")
		case unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp):
			mark(fmt.Sprintf("<U+%04X>", r))
		default:
			sb.Write(b[i : i+size])
		}
		i += size
	}
	return sb.String()
}
