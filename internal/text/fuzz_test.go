// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/text"
)

func FuzzLoad(f *testing.F) {
	for _, seed := range []string{
		"",
		"a",
		"a\nb\n",
		"a\nb",
		"a\r\nb\r\n",
		"a\r\nb\n",
		"a\r\r\n",
		"a\rb\r",
		"\r",
		"\n\n",
		"\xEF\xBB\xBFa\n",
		"\xEF\xBB\xBF",
		"\xEF\xBB\xBF\xEF\xBB\xBF\n",
		"\xEF\xBB",
		"\n\na\n\n",
		"a \t\n",
		"\x1b[2J\x07\x00ok\t\x9b\xe2\x80\xae \n",
		"\xff\xfe\n\xc3",
		strings.Repeat("long ", 2000) + "\r\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		doc := text.Load(raw)

		body, bom := raw, false
		if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
			body, bom = raw[3:], true
		}
		endsInLF := len(body) > 0 && body[len(body)-1] == '\n'
		pieces := bytes.Split(body, []byte{'\n'})
		var lf, crlf int
		for _, p := range pieces[:len(pieces)-1] {
			if len(p) > 0 && p[len(p)-1] == '\r' {
				crlf++
			} else {
				lf++
			}
		}
		wantLines := bytes.Count(body, []byte{'\n'})
		if len(body) > 0 && !endsInLF {
			wantLines++
		}
		wantEnding := text.NoLineEnding
		switch {
		case lf > 0 && crlf > 0:
			wantEnding = text.Mixed
		case crlf > 0:
			wantEnding = text.CRLF
		case lf > 0:
			wantEnding = text.LF
		}
		loneCR := !endsInLF && bytes.HasSuffix(body, []byte{'\r'})
		want := text.Facts{LineEnding: wantEnding, FinalNewline: endsInLF, LoneCR: loneCR, BOM: bom, Bytes: len(raw), Lines: wantLines}

		if doc.Facts != want {
			t.Errorf("facts = %+v, want %+v", doc.Facts, want)
		}
		if !bytes.Equal(doc.Raw, raw) {
			t.Errorf("raw = %q, want %q", doc.Raw, raw)
		}
		if doc.Lines.Len() != wantLines {
			t.Fatalf("%d lines, want %d", doc.Lines.Len(), wantLines)
		}
		for i, l := range slices.Collect(doc.Lines.Range(0, doc.Lines.Len())) {
			p := pieces[i]
			if len(p) > 0 && p[len(p)-1] == '\r' {
				p = p[:len(p)-1]
			}
			if !bytes.Equal(l, p) {
				t.Errorf("line %d = %q, want %q", i, l, p)
			}
		}
	})
}
