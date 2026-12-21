// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint_test

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"iter"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
)

func lines(s ...string) [][]byte {
	out := make([][]byte, len(s))
	for i, l := range s {
		out[i] = []byte(l)
	}
	return out
}

func rangeOf(ls [][]byte) fingerprint.Lines {
	return func(from, to int) iter.Seq[[]byte] { return slices.Values(ls[from:to]) }
}

func TestMatchesVectorsFromAnIndependentEncoder(t *testing.T) {
	tests := []struct {
		name string
		got  fingerprint.Fingerprint
		want string
	}{
		{"bytes", fingerprint.Bytes([]byte("hello\n")), "green mimic usual useful"},
		{"rest", fingerprint.Rest(slices.Values(lines("a", "b"))), "cyan canyon drastic curious"},
		{"prefix", fingerprint.Prefix(slices.Values(lines("a", "b")), true), "blue divert enroll moral"},
		{"window", fingerprint.Window(slices.Values([][]byte(nil)), true), "red doctor syrup thrive"},
	}
	for _, tt := range tests {
		if got := tt.got.String(); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestInputsThatMustDiffer(t *testing.T) {
	ab := lines("a", "b")
	tests := []struct {
		name string
		x, y fingerprint.Fingerprint
	}{
		{"rest and prefix", fingerprint.Rest(slices.Values(ab)), fingerprint.Prefix(slices.Values(ab), false)},
		{"prefix and window", fingerprint.Prefix(slices.Values(ab), false), fingerprint.Window(slices.Values(ab), false)},
		{"cut flag", fingerprint.Prefix(slices.Values(ab), false), fingerprint.Prefix(slices.Values(ab), true)},
		{"line boundaries", fingerprint.Rest(slices.Values(lines("ab"))), fingerprint.Rest(slices.Values(lines("a", "b")))},
		{"trailing empty line", fingerprint.Rest(slices.Values(lines("a"))), fingerprint.Rest(slices.Values(lines("a", "")))},
		{"trailing space", fingerprint.Rest(slices.Values(lines("a"))), fingerprint.Rest(slices.Values(lines("a ")))},
		{"bytes", fingerprint.Bytes([]byte("a\n")), fingerprint.Bytes([]byte("a\r\n"))},
	}
	for _, tt := range tests {
		if tt.x == tt.y {
			t.Errorf("%s: both are %v", tt.name, tt.x)
		}
	}
}

func TestEveryColourAndManyWordsAppear(t *testing.T) {
	colours := map[fingerprint.Colour]bool{}
	words := map[string]bool{}
	for i := range 4000 {
		fp := fingerprint.Rest(slices.Values(lines(strconv.Itoa(i))))
		colours[fp.Colour] = true
		for _, w := range fp.Words {
			words[w] = true
		}
	}
	if len(colours) != 8 {
		t.Errorf("saw %d colours, want 8", len(colours))
	}
	if len(words) < 2000 {
		t.Errorf("saw %d distinct words in 12000 draws, want at least 2000 of 2048", len(words))
	}
}

func TestColoursHaveNamesAndRGB(t *testing.T) {
	want := map[fingerprint.Colour]string{
		fingerprint.Red: "red", fingerprint.Orange: "orange", fingerprint.Yellow: "yellow",
		fingerprint.Green: "green", fingerprint.Cyan: "cyan", fingerprint.Blue: "blue",
		fingerprint.Purple: "purple", fingerprint.Pink: "pink",
	}
	hexes := map[string]bool{}
	for c, name := range want {
		if c.String() != name {
			t.Errorf("colour %d is named %q, want %q", c, c.String(), name)
		}
		hexes[c.Hex()] = true
	}
	if len(hexes) != 8 {
		t.Errorf("got %d distinct RGB values, want 8", len(hexes))
	}
}

// Dark picks white or black words for each colour. Either way the words
// keep a contrast of at least 4.5:1, the WCAG AA level for text.
func TestTheWordsAreReadableOnEveryColour(t *testing.T) {
	white, black := luminance(t, "#FFFFFF"), luminance(t, "#000000")
	for _, c := range []fingerprint.Colour{
		fingerprint.Red, fingerprint.Orange, fingerprint.Yellow, fingerprint.Green,
		fingerprint.Cyan, fingerprint.Blue, fingerprint.Purple, fingerprint.Pink,
	} {
		words, name := black, "black"
		if c.Dark() {
			words, name = white, "white"
		}
		background := luminance(t, c.Hex())
		ratio := (max(words, background) + 0.05) / (min(words, background) + 0.05)
		if ratio < 4.5 {
			t.Errorf("%s words on %s have a contrast of %.2f:1, want at least 4.5:1", name, c, ratio)
		}
	}
}

// luminance is the WCAG 2 relative luminance of a #RRGGBB colour.
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	var r, g, b uint8
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		t.Fatalf("colour %s: %v", hex, err)
	}
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// plain encodes a fingerprint the slow, obvious way: every length and every
// item goes to SHA-256 on its own.
func plain(t *testing.T, domain string, cut *bool, items ...[]byte) string {
	t.Helper()
	each := plainEach(t, domain, cut, items)
	return each[len(each)-1]
}

// plainEach is plain of items[:k] for every k from 0 to len(items).
func plainEach(t *testing.T, domain string, cut *bool, items [][]byte) []string {
	t.Helper()
	list, err := os.ReadFile("bip39_english.txt")
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(string(list))
	h := sha256.New()
	item := func(b []byte) {
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(len(b))))
		h.Write(b)
	}
	item([]byte("gapdiff " + domain))
	if cut != nil {
		flag := byte(0)
		if *cut {
			flag = 1
		}
		h.Write([]byte{flag})
	}
	say := func() string {
		v := binary.BigEndian.Uint64(h.Sum(nil))
		return strings.Join([]string{
			fingerprint.Colour(v >> 61).String(),
			words[v>>50&0x7FF], words[v>>39&0x7FF], words[v>>28&0x7FF],
		}, " ")
	}
	each := []string{say()}
	for _, b := range items {
		item(b)
		each = append(each, say())
	}
	return each
}

func fill(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i*7)
	}
	return b
}

// The fingerprint must not depend on how its input is gathered before it is
// hashed. These sizes put a line, or the length in front of it, on every
// side of 32 KiB and its multiples, and well past them.
func TestLongInputsMatchThePlainEncoding(t *testing.T) {
	sizes := []int{0, 1, 7, 8, 9, 100}
	for _, edge := range []int{32 << 10, 64 << 10} {
		for d := -40; d <= 40; d++ {
			sizes = append(sizes, edge+d)
		}
	}
	sizes = append(sizes, 200_000, 1<<20+3)
	yes, no := true, false
	for i, n := range sizes {
		// A short line, a line of the size under test, and two more lines, so
		// that the size under test starts at different places in the input.
		ls := [][]byte{fill(i%13, 1), fill(n, 2), fill(5, 3), fill(n/2, 4)}
		for _, c := range []struct {
			name      string
			got, want string
		}{
			{"Bytes", fingerprint.Bytes(ls[1]).String(), plain(t, "bytes", nil, ls[1])},
			{"Rest", fingerprint.Rest(slices.Values(ls)).String(), plain(t, "rest", nil, ls...)},
			{"Prefix", fingerprint.Prefix(slices.Values(ls), false).String(), plain(t, "prefix", &no, ls...)},
			{"Window cut", fingerprint.Window(slices.Values(ls[:2]), true).String(), plain(t, "window", &yes, ls[:2]...)},
		} {
			if c.got != c.want {
				t.Errorf("%s with a line of %d bytes = %q, want %q", c.name, n, c.got, c.want)
			}
		}
	}
}

// A search asks for prefixes of the same lines in any order, and each one
// hashes on from the states that earlier ones kept. Every prefix must still
// be its plain encoding.
func TestPrefixesMatchThePlainEncodingInAnyOrder(t *testing.T) {
	short := make([][]byte, 2000)
	for i := range short {
		short[i] = []byte("line " + strconv.Itoa(i))
	}
	// Lines of 0 to 16 KiB, about 7 MiB in all.
	varied := make([][]byte, 900)
	for i := range varied {
		varied[i] = fill(i*7919%(16<<10), byte(i))
	}
	sets := []struct {
		name  string
		lines [][]byte
	}{
		{"no lines", nil},
		{"short lines", short},
		{"lines longer than the buffer", [][]byte{fill(40<<10, 1), fill(3, 2), fill(100<<10, 3), nil, fill(32<<10-8, 5), fill(33<<10, 6)}},
		{"lines of a MiB and more", [][]byte{fill(1<<20+3, 1), fill(5, 2), fill(1<<20, 3), fill(1<<20-8, 4), nil, fill(2<<20, 6), fill(7, 7)}},
		{"several MiB of lines", varied},
	}
	yes, no := true, false
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a fixed seed makes the order repeatable, and nothing here is secret.
	for _, set := range sets {
		n := len(set.lines)
		want, wantCut := plainEach(t, "prefix", &no, set.lines), plainEach(t, "prefix", &yes, set.lines)
		up := make([]int, n+1)
		for k := range up {
			up[k] = k
		}
		down := slices.Clone(up)
		slices.Reverse(down)
		shuffled := slices.Clone(up)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		for _, order := range []struct {
			name string
			ks   []int
		}{{"ascending", up}, {"descending", down}, {"shuffled", shuffled}} {
			p := fingerprint.NewPrefixes(rangeOf(set.lines))
			check := func(k int, cut bool) {
				t.Helper()
				w := want[k]
				if cut {
					w = wantCut[k]
				}
				if got := p.Of(k, cut).String(); got != w {
					t.Fatalf("%s, k in %s order: Of(%d, %v) = %q, want %q", set.name, order.name, k, cut, got, w)
				}
			}
			for i, k := range order.ks {
				if i%97 == 0 {
					check(n, true)
					check(k, true)
				}
				check(k, false)
			}
			check(n, true)
		}
	}
}

func TestManyShortLinesMatchThePlainEncoding(t *testing.T) {
	for _, n := range []int{1, 2, 1000, 4095, 4096, 4097, 100_000} {
		ls := make([][]byte, n)
		for i := range ls {
			ls[i] = []byte(strconv.Itoa(i % 977))
		}
		if got, want := fingerprint.Rest(slices.Values(ls)).String(), plain(t, "rest", nil, ls...); got != want {
			t.Errorf("Rest of %d lines = %q, want %q", n, got, want)
		}
	}
}

// A fingerprint of lines used to allocate once per line.
func TestALineFingerprintDoesNotAllocatePerLine(t *testing.T) {
	ls := make([][]byte, 10_000)
	for i := range ls {
		ls[i] = []byte("a line of ordinary length")
	}
	if got := testing.AllocsPerRun(10, func() { fingerprint.Rest(slices.Values(ls)) }); got > 20 {
		t.Errorf("Rest of %d lines allocates %v times", len(ls), got)
	}
}

func BenchmarkRest(b *testing.B) {
	ls := make([][]byte, 1_000_000)
	size := 0
	for i := range ls {
		ls[i] = []byte("service.123.option = some value of ordinary length")
		size += len(ls[i])
	}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		fingerprint.Rest(slices.Values(ls))
	}
}

// BenchmarkBisect times the halving steps of a search for one changed line
// near the end of 1 million lines. The doubling steps before them run
// untimed, and leave the states that the halving steps hash on from.
func BenchmarkBisect(b *testing.B) {
	ls := make([][]byte, 1_000_000)
	for i := range ls {
		ls[i] = []byte("service.123.option = some value of ordinary length")
	}
	// The prefix lengths a search asks for when only line changed differs:
	// doubling until a prefix holds that line, then halving down to it.
	changed := len(ls) - 1000
	var gallop, bisect []int
	lo, hi := 0, 8
	for ; hi <= changed; lo, hi = hi, 2*hi {
		gallop = append(gallop, hi)
	}
	gallop = append(gallop, hi)
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		bisect = append(bisect, mid)
		if mid > changed {
			hi = mid
		} else {
			lo = mid
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		p := fingerprint.NewPrefixes(rangeOf(ls))
		for _, k := range gallop {
			p.Of(min(k, len(ls)), k > len(ls))
		}
		b.StartTimer()
		for _, k := range bisect {
			p.Of(min(k, len(ls)), k > len(ls))
		}
	}
}
