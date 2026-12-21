// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint_test

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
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

func TestMatchesVectorsFromAnIndependentEncoder(t *testing.T) {
	tests := []struct {
		name string
		got  fingerprint.Fingerprint
		want string
	}{
		{"bytes", fingerprint.Bytes([]byte("hello\n")), "green mimic usual useful"},
		{"rest", fingerprint.Rest(lines("a", "b")), "cyan canyon drastic curious"},
		{"prefix", fingerprint.Prefix(lines("a", "b"), true), "blue divert enroll moral"},
		{"window", fingerprint.Window(nil, true), "red doctor syrup thrive"},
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
		{"rest and prefix", fingerprint.Rest(ab), fingerprint.Prefix(ab, false)},
		{"prefix and window", fingerprint.Prefix(ab, false), fingerprint.Window(ab, false)},
		{"cut flag", fingerprint.Prefix(ab, false), fingerprint.Prefix(ab, true)},
		{"line boundaries", fingerprint.Rest(lines("ab")), fingerprint.Rest(lines("a", "b"))},
		{"trailing empty line", fingerprint.Rest(lines("a")), fingerprint.Rest(lines("a", ""))},
		{"trailing space", fingerprint.Rest(lines("a")), fingerprint.Rest(lines("a "))},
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
		fp := fingerprint.Rest(lines(strconv.Itoa(i)))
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
	for _, b := range items {
		item(b)
	}
	v := binary.BigEndian.Uint64(h.Sum(nil))
	return strings.Join([]string{
		fingerprint.Colour(v >> 61).String(),
		words[v>>50&0x7FF], words[v>>39&0x7FF], words[v>>28&0x7FF],
	}, " ")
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
	fill := func(n int, seed byte) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = seed + byte(i*7)
		}
		return b
	}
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
			{"Rest", fingerprint.Rest(ls).String(), plain(t, "rest", nil, ls...)},
			{"Prefix", fingerprint.Prefix(ls, false).String(), plain(t, "prefix", &no, ls...)},
			{"Window cut", fingerprint.Window(ls[:2], true).String(), plain(t, "window", &yes, ls[:2]...)},
		} {
			if c.got != c.want {
				t.Errorf("%s with a line of %d bytes = %q, want %q", c.name, n, c.got, c.want)
			}
		}
	}
}

func TestManyShortLinesMatchThePlainEncoding(t *testing.T) {
	for _, n := range []int{1, 2, 1000, 4095, 4096, 4097, 100_000} {
		ls := make([][]byte, n)
		for i := range ls {
			ls[i] = []byte(strconv.Itoa(i % 977))
		}
		if got, want := fingerprint.Rest(ls).String(), plain(t, "rest", nil, ls...); got != want {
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
	if got := testing.AllocsPerRun(10, func() { fingerprint.Rest(ls) }); got > 20 {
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
		fingerprint.Rest(ls)
	}
}
