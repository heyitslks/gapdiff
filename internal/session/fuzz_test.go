// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package session_test

import (
	"slices"
	"strings"
	"testing"
)

func FuzzCompare(f *testing.F) {
	base := numbered(20)
	modify := func(i int) string {
		return file(edit(base, func(l []string) []string { l[i] = "changed"; return l }))
	}
	for _, seed := range [][2]string{
		{file(base), file(base)},
		{"", ""},
		{"", file(base)},
		{file(base), strings.ReplaceAll(file(base), "\n", "\r\n")},
		{file(base), "\xEF\xBB\xBF" + file(base)},
		{file(base), strings.TrimSuffix(file(base), "\n")},
		{file(base), modify(0)},
		{file(base), modify(9)},
		{file(base), modify(19)},
		{file(base), file(slices.Insert(slices.Clone(base), 9, "new"))},
		{file(base), file(slices.Delete(slices.Clone(base), 9, 10))},
		{file(base), file(append(slices.Clone(base), "x", "y", "z"))},
		{file(base), file(base[:15])},
		{"a\r\nb\nc\r\n", "a\nb\r\nc\n"},
		{"a\rb\r", "a\nb\n"},
		{"a\n\r", "a\n\n"},
		{"\x1b[2J\x07\x00ok\t\x9b\xe2\x80\xae \n", "\x1b[2J\x07ok\n"},
		{"\xff\xfe\n\xc3\n", "\xff\n\xc3\n"},
		{strings.Repeat("long ", 150) + "\n", strings.Repeat("long ", 149) + "lang\n"},
		{"\x00end of file\n", ""},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		// simulate costs about lines times places and gives up after
		// maxSteps. 1 KiB a side keeps the worst case near 0.2 seconds.
		if len(a) > 1<<10 || len(b) > 1<<10 {
			t.Skip("larger than 1 KiB")
		}
		checkResult(t, a, b, simulate(t, a, b))
	})
}
