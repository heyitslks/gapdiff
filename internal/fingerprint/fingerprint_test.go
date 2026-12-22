// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/text"
)

func rest(content string) fingerprint.Fingerprint {
	return fingerprint.NewLeaves(text.Load([]byte(content)), 0).Rest()
}

func prefix(content string, k int, cut bool) fingerprint.Fingerprint {
	return fingerprint.NewLeaves(text.Load([]byte(content)), 0).Prefix(k, cut)
}

// The wanted values come from a separate encoder in Python, which follows the
// format in docs/ARCHITECTURE.md. Two people can run two versions of gapdiff,
// so a change to any of them is a breaking change.
func TestMatchesVectorsFromAnIndependentEncoder(t *testing.T) {
	// 648,900 bytes in 3 chunks, and 30,001 lines in 30 leaves.
	var b strings.Builder
	b.WriteString("\xEF\xBB\xBF")
	for i := range 30_000 {
		fmt.Fprintf(&b, "line %d of a file\r\n", i)
	}
	b.WriteString("the end")
	big, small, empty := text.Load([]byte(b.String())), text.Load([]byte("hello\n")), text.Load(nil)
	from := func(anchor int) *fingerprint.Leaves { return fingerprint.NewLeaves(big, anchor) }
	for _, tt := range []struct {
		name string
		got  fingerprint.Fingerprint
		want string
	}{
		{"bytes of a small file", fingerprint.Bytes(small), "yellow resist giggle thank"},
		{"bytes of an empty file", fingerprint.Bytes(empty), "orange coin dwarf spare"},
		{"bytes of a big file", fingerprint.Bytes(big), "green joke control claw"},
		{"rest of a small file", fingerprint.NewLeaves(small, 0).Rest(), "cyan flock river drop"},
		{"rest from line 0", from(0).Rest(), "blue rather pupil talk"},
		{"rest from line 5000", from(5000).Rest(), "pink plastic risk robust"},
		{"rest from the end", from(30_001).Rest(), "purple boss stick huge"},
		{"8 lines", from(5000).Prefix(8, false), "orange devote dynamic domain"},
		{"1 leaf", from(5000).Prefix(1024, false), "orange need rocket toss"},
		{"3000 lines", from(5000).Prefix(3000, false), "orange wide heart edit"},
		{"all lines and more", from(5000).Prefix(25_001, true), "red pipe around orient"},
		{"window", fingerprint.Window(big, 7), "green wage clown obvious"},
		{"window at the last line", fingerprint.Window(big, 30_000), "cyan atom glimpse reform"},
		{"window at the end", fingerprint.Window(big, 30_001), "red doctor syrup thrive"},
	} {
		if got := tt.got.String(); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestInputsThatMustDiffer(t *testing.T) {
	ab := "a\nb\nc\n"
	window := func(content string) fingerprint.Fingerprint { return fingerprint.Window(text.Load([]byte(content)), 0) }
	for _, tt := range []struct {
		name string
		x, y fingerprint.Fingerprint
	}{
		{"rest and prefix", rest(ab), prefix(ab, 3, false)},
		{"prefix and window", prefix(ab, 3, false), window(ab)},
		{"cut flag", prefix(ab, 3, false), prefix(ab, 3, true)},
		{"line boundaries", rest("ab\n"), rest("a\nb\n")},
		{"line boundaries in a window", window("ab\nc\nd\n"), window("a\nbc\nd\n")},
		{"trailing empty line", rest("a\n"), rest("a\n\n")},
		{"trailing empty line at the end of a window", window("a\n"), window("a\n\n")},
		{"trailing space", rest("a\n"), rest("a \n")},
		{"second CR", rest("a\r\n"), rest("a\r\r\n")},
		{"bytes", fingerprint.Bytes(text.Load([]byte("a\n"))), fingerprint.Bytes(text.Load([]byte("a\r\n")))},
	} {
		if tt.x == tt.y {
			t.Errorf("%s: both are %v", tt.name, tt.x)
		}
	}
}

func TestEveryColourAndManyWordsAppear(t *testing.T) {
	colours := map[fingerprint.Colour]bool{}
	words := map[string]bool{}
	for i := range 4000 {
		fp := rest(strconv.Itoa(i))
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

// plain encodes a fingerprint the slow, obvious way, from pieces of the file
// that are all in memory.
func plain(t *testing.T, round string, cut *bool, leaves [][]byte) string {
	t.Helper()
	list, err := os.ReadFile("bip39_english.txt")
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(string(list))
	name := "gapdiff " + round
	root := append(binary.BigEndian.AppendUint64(nil, uint64(len(name))), name...)
	if cut != nil {
		root = append(root, map[bool]byte{false: 0, true: 1}[*cut])
	}
	for _, leaf := range leaves {
		sum := sha256.Sum256(leaf)
		root = append(root, sum[:]...)
	}
	sum := sha256.Sum256(root)
	v := binary.BigEndian.Uint64(sum[:])
	return strings.Join([]string{
		fingerprint.Colour(v >> 61).String(),
		words[v>>50&0x7FF], words[v>>39&0x7FF], words[v>>28&0x7FF],
	}, " ")
}

// plainFile is a file and its lines, split the plain way.
type plainFile struct {
	raw   []byte
	lines [][]byte
}

func plainFileOf(raw []byte) plainFile {
	pieces := bytes.Split(bytes.TrimPrefix(raw, []byte("\xEF\xBB\xBF")), []byte("\n"))
	if last := len(pieces) - 1; len(pieces[last]) == 0 {
		pieces = pieces[:last]
	}
	for i, p := range pieces {
		pieces[i] = bytes.TrimSuffix(p, []byte("\r"))
	}
	return plainFile{raw, pieces}
}

func (f plainFile) bytes(t *testing.T) string {
	t.Helper()
	return plain(t, "bytes", nil, slices.Collect(slices.Chunk(f.raw, 256<<10)))
}

// leaves are the lines from one up to another in groups of n, each line
// followed by an LF.
func (f plainFile) leaves(from, to, n int) [][]byte {
	var out [][]byte
	for group := range slices.Chunk(f.lines[from:to], n) {
		out = append(out, append(bytes.Join(group, []byte("\n")), '\n'))
	}
	return out
}

func (f plainFile) rest(t *testing.T, anchor int) string {
	t.Helper()
	return plain(t, "rest", nil, f.leaves(anchor, len(f.lines), 1024))
}

func (f plainFile) prefix(t *testing.T, anchor, k int, cut bool) string {
	t.Helper()
	return plain(t, "prefix", &cut, f.leaves(anchor, anchor+k, 1024))
}

func (f plainFile) window(t *testing.T, line int) string {
	t.Helper()
	cut := line+3 > len(f.lines)
	return plain(t, "window", &cut, f.leaves(line, min(line+3, len(f.lines)), 1))
}

// Files of every size around one and two leaves, from every anchor near the
// start, a leaf and the end, with every prefix near the end of a leaf.
func TestLeavesMatchThePlainEncodingAroundTheirEnds(t *testing.T) {
	var b bytes.Buffer
	ends := []int{0}
	for i := range 2100 {
		fmt.Fprintf(&b, "%d%s", i*i, []string{"\n", "\r\n"}[i%2])
		ends = append(ends, b.Len())
	}
	near := func(max int, at ...int) []int {
		var out []int
		for _, a := range at {
			for d := -2; d <= 2; d++ {
				if n := a + d; n >= 0 && n <= max {
					out = append(out, n)
				}
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	checked := 0
	for _, n := range near(2100, 0, 1024, 2048, 2100) {
		f := plainFileOf(b.Bytes()[:ends[n]])
		doc := text.Load(f.raw)
		for _, anchor := range near(n, 0, 7, 1024, n) {
			fresh, used := fingerprint.NewLeaves(doc, anchor), fingerprint.NewLeaves(doc, anchor)
			if got, want := used.Rest().String(), f.rest(t, anchor); got != want {
				t.Fatalf("%d lines: rest from %d = %q, want %q", n, anchor, got, want)
			}
			for _, k := range near(n-anchor, 0, 8, 1024, 2048, n-anchor) {
				for _, cut := range []bool{false, true} {
					want := f.prefix(t, anchor, k, cut)
					if got := used.Prefix(k, cut).String(); got != want {
						t.Fatalf("%d lines: %d lines from %d, cut %v, after the rest = %q, want %q", n, k, anchor, cut, got, want)
					}
					if got := fresh.Prefix(k, cut).String(); got != want {
						t.Fatalf("%d lines: %d lines from %d, cut %v, without the rest = %q, want %q", n, k, anchor, cut, got, want)
					}
					checked++
				}
			}
			if got, want := fresh.Rest().String(), f.rest(t, anchor); got != want {
				t.Fatalf("%d lines: rest from %d after the prefixes = %q, want %q", n, anchor, got, want)
			}
		}
	}
	t.Logf("%d prefixes agree", checked)
}

func ordinaryFile(lines int) *text.Document {
	return text.Load([]byte(strings.Repeat("service.123.option = some value of ordinary length\n", lines)))
}

// A fingerprint that covers the file, and a search for words that no line
// shows, must not allocate for each line.
func TestNoFingerprintAllocatesPerLine(t *testing.T) {
	doc := ordinaryFile(100_000)
	most := float64(50 + 50*runtime.GOMAXPROCS(0))
	for name, f := range map[string]func(){
		"Rest": func() { fingerprint.NewLeaves(doc, 0).Rest() },
		"Find": func() { fingerprint.Find(doc, 0, [3]string{"zoo", "zoo", "zoo"}) },
	} {
		if got := testing.AllocsPerRun(5, f); got > most {
			t.Errorf("%s of %d lines allocates %v times, want at most %v", name, doc.Facts.Lines, got, most)
		}
	}
}

func BenchmarkRest(b *testing.B) {
	doc := ordinaryFile(2_000_000)
	b.SetBytes(int64(doc.Facts.Bytes))
	b.ReportAllocs()
	for b.Loop() {
		fingerprint.NewLeaves(doc, 0).Rest()
	}
}

func BenchmarkFind(b *testing.B) {
	doc := ordinaryFile(2_000_000)
	b.SetBytes(int64(doc.Facts.Bytes))
	b.ReportAllocs()
	for b.Loop() {
		fingerprint.Find(doc, 0, [3]string{"zoo", "zoo", "zoo"})
	}
}

// BenchmarkSearch times the search steps for one changed line near the end of
// a file, after the Rest round that comes before them.
func BenchmarkSearch(b *testing.B) {
	doc := ordinaryFile(1_000_000)
	n := doc.Facts.Lines
	changed := n - 1000
	l := fingerprint.NewLeaves(doc, 0)
	l.Rest()
	b.ReportAllocs()
	for b.Loop() {
		ask := func(k int) { l.Prefix(min(k, n), k > n) }
		lo, hi := 0, 8
		for ask(hi); hi <= changed; ask(hi) {
			lo, hi = hi, 2*hi
		}
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			ask(mid)
			if mid > changed {
				hi = mid
			} else {
				lo = mid
			}
		}
	}
}
