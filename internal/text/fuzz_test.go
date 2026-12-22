// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"math/rand/v2"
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
		rng := rand.New(rand.NewPCG(7, 256)) //nolint:gosec // G404: a fixed seed repeats the same ranges for the same input.
		if err := differences(rng, text.Load(raw), plainOf(raw)); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	})
}
