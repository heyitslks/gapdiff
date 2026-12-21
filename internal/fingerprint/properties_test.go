// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
)

// randomLineLength picks a line length from a mix that puts lines and their
// length fields on both sides of the 32 KiB hashing buffer and its
// multiples, with short and empty lines in between.
func randomLineLength(rng *rand.Rand) int {
	switch rng.IntN(10) {
	case 0:
		return 0
	case 1, 2:
		return (1+rng.IntN(2))*(32<<10) + rng.IntN(81) - 40
	case 3:
		return rng.IntN(100 << 10)
	default:
		return rng.IntN(200)
	}
}

func randomLines(rng *rand.Rand, n int, length func(*rand.Rand) int) [][]byte {
	ls := make([][]byte, n)
	for i := range ls {
		ls[i] = fill(length(rng), byte(i))
	}
	return ls
}

// Property, guarding 3402845 (#21), which sends a fingerprint to SHA-256
// through a 32 KiB buffer: for any lines, Bytes, Rest, Prefix and Window
// show what the plain encoding shows, one SHA-256 write per length and per
// line, so two versions of gapdiff still agree on every fingerprint.
func TestPropertyBufferedFingerprintsEqualThePlainEncoding(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 3402845)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	yes, no := true, false
	for c := range 150 {
		ls := randomLines(rng, rng.IntN(12), randomLineLength)
		cut := rng.IntN(2) == 0
		cutFlag := &no
		if cut {
			cutFlag = &yes
		}
		raw := fill(randomLineLength(rng), byte(c))
		for _, f := range []struct {
			name      string
			got, want string
		}{
			{"Bytes", fingerprint.Bytes(raw).String(), plain(t, "bytes", nil, raw)},
			{"Rest", fingerprint.Rest(slices.Values(ls)).String(), plain(t, "rest", nil, ls...)},
			{"Prefix", fingerprint.Prefix(slices.Values(ls), cut).String(), plain(t, "prefix", cutFlag, ls...)},
			{"Window", fingerprint.Window(slices.Values(ls), cut).String(), plain(t, "window", cutFlag, ls...)},
		} {
			if f.got != f.want {
				t.Fatalf("case %d: %s of %d lines (cut %v) = %q, want %q", c, f.name, len(ls), cut, f.got, f.want)
			}
		}
	}
}

// Property, guarding bf88283 (#23), which hashes a search prefix on from
// the SHA-256 state at the nearest earlier mark: for any lines and any
// sequence of calls on one Prefixes, Of(k, cut) is Prefix(lines[:k], cut),
// whatever k and cut the calls before it asked for.
func TestPropertyPrefixesOfEqualsPrefixInAnyCallOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 0xbf88283)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	short := func(rng *rand.Rand) int { return rng.IntN(40) }
	// Lines up to 24 KiB, so that a few hundred of them pass the mark that
	// Of keeps after every MiB of input.
	long := func(rng *rand.Rand) int { return rng.IntN(24 << 10) }
	checked := 0
	for _, set := range []struct {
		name   string
		cases  int
		lines  int
		length func(*rand.Rand) int
		// calls is how many prefixes to ask for, or 0 for a random number.
		calls int
	}{
		{"short lines", 300, 60, short, 0},
		{"lines around the buffer size", 40, 12, randomLineLength, 0},
		{"MiBs of lines", 6, 400, long, 12},
	} {
		for c := range set.cases {
			ls := randomLines(rng, rng.IntN(set.lines+1), set.length)
			p := fingerprint.NewPrefixes(rangeOf(ls))
			calls := set.calls
			if calls == 0 {
				calls = 1 + rng.IntN(3*len(ls)+3)
			}
			for call := range calls {
				k, cut := rng.IntN(len(ls)+1), rng.IntN(4) == 0
				if got, want := p.Of(k, cut), fingerprint.Prefix(slices.Values(ls[:k]), cut); got != want {
					t.Fatalf("%s, case %d, call %d on %d lines: Of(%d, %v) = %v, want %v",
						set.name, c, call, len(ls), k, cut, got, want)
				}
				checked++
			}
		}
	}
	t.Logf("%d calls agree", checked)
}
