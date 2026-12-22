// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package fingerprint turns a file, or a range of its lines, into a colour
// and three words that two people can compare by reading them out.
package fingerprint

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"hash"
	"iter"
	"slices"
	"sort"
	"strings"
)

// Colour is one of the 8 fingerprint colours.
type Colour uint8

// The 8 fingerprint colours.
const (
	Red Colour = iota
	Orange
	Yellow
	Green
	Cyan
	Blue
	Purple
	Pink
)

var colours = [8]struct {
	name string
	hex  string
	dark bool
}{
	Red:    {"red", "#E6194B", true},
	Orange: {"orange", "#F58231", false},
	Yellow: {"yellow", "#FFE119", false},
	Green:  {"green", "#3CB44B", false},
	Cyan:   {"cyan", "#42D4F4", false},
	Blue:   {"blue", "#4363D8", true},
	Purple: {"purple", "#911EB4", true},
	Pink:   {"pink", "#F032E6", false},
}

func (c Colour) String() string { return colours[c].name }

// Hex is the colour's fixed RGB value as #RRGGBB.
func (c Colour) Hex() string { return colours[c].hex }

// Dark reports whether white text reads better than black on this colour.
func (c Colour) Dark() bool { return colours[c].dark }

// Fingerprint is what two people compare: one of 8 colours and 3 of 2048
// words, 36 bits of a SHA-256 digest.
type Fingerprint struct {
	Colour Colour
	Words  [3]string
}

func (f Fingerprint) String() string {
	return f.Colour.String() + " " + strings.Join(f.Words[:], " ")
}

//go:embed bip39_english.txt
var wordlist string

var words = strings.Fields(wordlist)

// IsWord says whether a fingerprint can show w.
func IsWord(w string) bool { return slices.Contains(words, w) }

// Bytes fingerprints a whole file byte for byte.
func Bytes(raw []byte) Fingerprint {
	h := start("bytes")
	item(h, raw)
	return finish(h)
}

// Rest fingerprints all lines from an anchor to the end of the file.
func Rest(lines iter.Seq[[]byte]) Fingerprint {
	h := start("rest")
	items(h, lines)
	return finish(h)
}

// Prefix fingerprints up to k lines after an anchor. cut says that the file
// ended before k lines.
func Prefix(lines iter.Seq[[]byte], cut bool) Fingerprint {
	h := start("prefix")
	flag(h, cut)
	items(h, lines)
	return finish(h)
}

// Lines yields the half-open range of lines between two line indexes.
type Lines func(from, to int) iter.Seq[[]byte]

// Prefixes fingerprints prefixes of the lines after one anchor, as Prefix
// does. A search asks for many prefixes of the same lines, so Prefixes keeps
// the SHA-256 state at marks along them, and a prefix hashes only the lines
// after the nearest mark.
type Prefixes struct {
	lines Lines
	// buf is the buffer that Of gathers input in, empty between calls.
	buf []byte
	// marks are sorted by line count, with no count twice. marks[0] is at 0
	// lines.
	marks []mark
	// cut is the cut prefix of cutAt lines, or cutAt is -1. The cut flag is
	// hashed before the lines, so a cut prefix shares no state with marks.
	cutAt int
	cut   Fingerprint
}

// mark is the state after the domain, the cut flag false and that many
// lines.
type mark struct {
	lines int
	sum   hash.Hash
}

// markEvery is how many bytes of input go into the hash before Of keeps a
// mark that nobody asked for.
const markEvery = 1 << 20

// NewPrefixes prepares to fingerprint prefixes of lines.
func NewPrefixes(lines Lines) *Prefixes {
	h := start("prefix")
	flag(h, false)
	h.flush()
	return &Prefixes{lines: lines, buf: h.buf, marks: []mark{{0, h.sum}}, cutAt: -1}
}

// Of is Prefix(lines(0, k), cut) for the lines given to NewPrefixes. It hashes
// from the last mark at or before k, and keeps a mark at k and after every
// markEvery bytes on the way.
func (p *Prefixes) Of(k int, cut bool) Fingerprint {
	if cut {
		if p.cutAt != k {
			p.cutAt, p.cut = k, Prefix(p.lines(0, k), true)
		}
		return p.cut
	}
	i := sort.Search(len(p.marks), func(i int) bool { return p.marks[i].lines > k }) - 1
	at := p.marks[i]
	h := &hasher{sum: clone(at.sum), buf: p.buf}
	var added []mark
	since, done := 0, at.lines
	for l := range p.lines(at.lines, k) {
		item(h, l)
		done++
		since += 8 + len(l)
		if since >= markEvery && done < k {
			h.flush()
			added = append(added, mark{done, clone(h.sum)})
			since = 0
		}
	}
	f := finish(h)
	if k > at.lines {
		// No mark lies after at and at or before k.
		p.marks = slices.Insert(p.marks, i+1, append(added, mark{k, h.sum})...)
	}
	return f
}

// Window fingerprints the realign window at a cursor. cut says that the file
// ended inside the window. A search for a window fingerprints one per line of
// the file, so its buffer is small.
func Window(lines iter.Seq[[]byte], cut bool) Fingerprint {
	h := startSized("window", 512)
	flag(h, cut)
	items(h, lines)
	return finish(h)
}

// hasher gathers what a fingerprint covers in a buffer and hashes it a
// buffer at a time. A fingerprint of lines is two short writes per line, and
// SHA-256 is slow when it gets them one by one.
type hasher struct {
	sum hash.Hash
	buf []byte
}

func start(domain string) *hasher { return startSized(domain, 32<<10) }

func startSized(domain string, size int) *hasher {
	h := &hasher{sum: sha256.New(), buf: make([]byte, 0, size)}
	item(h, []byte("gapdiff "+domain))
	return h
}

// clone copies a SHA-256 state, which crypto/sha256 can always do.
func clone(sum hash.Hash) hash.Hash {
	if c, ok := sum.(hash.Cloner); ok {
		if d, err := c.Clone(); err == nil {
			return d
		}
	}
	panic("fingerprint: cannot copy a SHA-256 state")
}

func (h *hasher) flush() {
	h.sum.Write(h.buf)
	h.buf = h.buf[:0]
}

// flag follows the domain, so the buffer has room for it.
func flag(h *hasher, b bool) {
	if b {
		h.buf = append(h.buf, 1)
	} else {
		h.buf = append(h.buf, 0)
	}
}

func items(h *hasher, lines iter.Seq[[]byte]) {
	for l := range lines {
		item(h, l)
	}
}

func item(h *hasher, b []byte) {
	if len(b)+8 > cap(h.buf)-len(h.buf) {
		h.flush()
	}
	h.buf = binary.BigEndian.AppendUint64(h.buf, uint64(len(b)))
	if len(b) > cap(h.buf)-len(h.buf) {
		h.flush()
		h.sum.Write(b)
		return
	}
	h.buf = append(h.buf, b...)
}

func finish(h *hasher) Fingerprint {
	h.flush()
	v := binary.BigEndian.Uint64(h.sum.Sum(nil))
	return Fingerprint{
		Colour: Colour(v >> 61),
		Words: [3]string{
			words[v>>50&0x7FF],
			words[v>>39&0x7FF],
			words[v>>28&0x7FF],
		},
	}
}
