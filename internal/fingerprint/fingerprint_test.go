// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint_test

import (
	"fmt"
	"math"
	"strconv"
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
