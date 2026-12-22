// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint_test

import (
	"bytes"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/text"
)

// randomFile is a file of up to about 2 MiB, with short lines, lines longer
// than a chunk of the file, or both, and any line endings.
func randomFile(rng *rand.Rand) []byte {
	longest := []int{4, 60, 5_000, 400_000}[rng.IntN(4)]
	ends := [][]string{{"\n"}, {"\r\n"}, {"\n", "\r\n", "\r\r\n"}}[rng.IntN(3)]
	var b bytes.Buffer
	if rng.IntN(4) == 0 {
		b.WriteString("\xEF\xBB\xBF")
	}
	for size := rng.IntN([]int{100, 30_000, 2 << 20}[rng.IntN(3)]); b.Len() < size; {
		b.Write(bytes.Repeat([]byte{byte('a' + rng.IntN(26))}, rng.IntN(longest))) //nolint:gosec // G115: a letter fits in a byte.
		b.WriteString(ends[rng.IntN(len(ends))])
	}
	if rng.IntN(3) == 0 {
		b.WriteString("no line break")
	}
	return b.Bytes()
}

// For any file, any anchor, any number of cores and any order of the calls,
// every fingerprint is the plain encoding of what it covers. So two people get
// the same one from the same text, whatever machine each of them has.
func TestPropertyEveryFingerprintIsThePlainEncoding(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	rng := rand.New(rand.NewPCG(35, 1024)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	prefixes := 0
	for c := range 120 {
		runtime.GOMAXPROCS([]int{1, 2, 3, 16}[rng.IntN(4)])
		f := plainFileOf(randomFile(rng))
		doc := text.Load(f.raw)
		n := len(f.lines)
		check := func(what, got, want string) {
			t.Helper()
			if got != want {
				t.Fatalf("case %d, %d bytes, %d lines: %s = %q, want %q", c, len(f.raw), n, what, got, want)
			}
		}
		check("Bytes", fingerprint.Bytes(doc).String(), f.bytes(t))
		for range 3 {
			anchor := rng.IntN(n + 1)
			l := fingerprint.NewLeaves(doc, anchor)
			for range 1 + rng.IntN(8) {
				if rng.IntN(4) == 0 {
					check("Rest", l.Rest().String(), f.rest(t, anchor))
					continue
				}
				k, cut := rng.IntN(n-anchor+1), rng.IntN(4) == 0
				check("Prefix", l.Prefix(k, cut).String(), f.prefix(t, anchor, k, cut))
				prefixes++
			}
			line := max(anchor, rng.IntN(n+1))
			check("Window", fingerprint.Window(doc, line).String(), f.window(t, line))
		}
		if doc.Err() != nil {
			t.Fatal(doc.Err())
		}
	}
	t.Logf("%d prefixes agree", prefixes)
}

// Find looks at many places at once. The one it gives must still be the first
// place from the start line on that shows the words, the end of the file
// included, and nothing if there is none.
func TestPropertyFindGivesTheFirstPlaceThatShowsTheWords(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	rng := rand.New(rand.NewPCG(36, 3)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	missing := 0
	for c := range 60 {
		runtime.GOMAXPROCS([]int{1, 4, 16}[rng.IntN(3)])
		// Few different lines, so that most windows are at several places. Long
		// ones make the file large enough for several tasks.
		pad := strings.Repeat("x", []int{0, 3_000}[rng.IntN(2)])
		var raw bytes.Buffer
		for range rng.IntN(2_000) {
			raw.WriteString([]string{"a", "b", "c", "d", ""}[rng.IntN(5)] + pad + "\n")
		}
		f := plainFileOf(raw.Bytes())
		doc := text.Load(f.raw)
		n := len(f.lines)
		places := map[string][]int{}
		for line := range n + 1 {
			_, words, _ := strings.Cut(fingerprint.Window(doc, line).String(), " ")
			places[words] = append(places[words], line)
		}
		for range 30 {
			from, at := rng.IntN(n+1), rng.IntN(n+1)
			words := fingerprint.Window(doc, at).Words
			want, there := 0, false
			for _, line := range places[strings.Join(words[:], " ")] {
				if line >= from {
					want, there = line, true
					break
				}
			}
			if !there {
				missing++
			}
			got, found := fingerprint.Find(doc, from, words)
			if found != there || found && got != want {
				t.Fatalf("case %d, %d lines: the words at line %d, from line %d on = %d, %v, want %d, %v", c, n, at, from, got, found, want, there)
			}
		}
	}
	if missing == 0 {
		t.Error("every search found its words, so none showed what Find does without a match")
	}
}
