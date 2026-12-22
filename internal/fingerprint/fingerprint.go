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
	"runtime"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/heyitslks/gapdiff/internal/text"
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

// A fingerprint is one SHA-256 over the name of the kind of round, in some
// rounds a flag, and the digests of its leaves. A leaf is a piece of what the
// fingerprint covers, so that every core can hash another leaf. Two people
// compare the result, so a change to a name or to the size of a leaf makes two
// versions of gapdiff disagree.
type digest = [sha256.Size]byte

// leafLines is how many lines a leaf of Rest and Prefix covers, counted from
// the anchor. The lines before the anchor can differ between the two sides,
// so a leaf that counted from the start of the file would never match.
const leafLines = 1024

// WindowLines is how many lines a realign window covers.
const WindowLines = 3

// Bytes fingerprints a whole file byte for byte. Its leaves are the chunks
// that the file was read in.
func Bytes(doc *text.Document) Fingerprint {
	h := sha256.New()
	h.Write(name(nil, "bytes"))
	for sum := range doc.Sums() {
		h.Write(sum[:])
	}
	return show(digest(h.Sum(nil)))
}

// Leaves fingerprints the lines after one anchor. The Rest round and every
// search step from an anchor share their leaves, so Leaves keeps the digests.
type Leaves struct {
	doc    *text.Document
	anchor int
	// sums are the digests of the first leaves, as many as were needed yet.
	sums []digest
}

// NewLeaves prepares to fingerprint the lines of doc from anchor on.
func NewLeaves(doc *text.Document, anchor int) *Leaves {
	return &Leaves{doc: doc, anchor: anchor}
}

// Rest fingerprints all lines from the anchor to the end of the file.
func (l *Leaves) Rest() Fingerprint {
	h := sha256.New()
	h.Write(name(nil, "rest"))
	l.write(h, l.doc.Facts.Lines-l.anchor)
	return show(digest(h.Sum(nil)))
}

// Prefix fingerprints the first k lines from the anchor on. cut says that the
// round asks about more lines than the file has.
func (l *Leaves) Prefix(k int, cut bool) Fingerprint {
	h := sha256.New()
	h.Write(flag(name(nil, "prefix"), cut))
	l.write(h, k)
	return show(digest(h.Sum(nil)))
}

// write writes the digests of the leaves of the first k lines to h. The last
// leaf is shorter if k is no multiple of leafLines, and is not kept unless the
// file ends there.
func (l *Leaves) write(h hash.Hash, k int) {
	n := k / leafLines
	if from, to := l.span(n); to == l.anchor+k && from < to {
		n++
	}
	l.fill(n)
	for i := range l.sums[:n] {
		h.Write(l.sums[i][:])
	}
	if from, _ := l.span(n); from < l.anchor+k {
		r := l.doc.Reader()
		r.Seek(from)
		var part digest
		leaf(&part, sha256.New(), r, l.anchor+k-from)
		h.Write(part[:])
	}
}

// span is the half-open range of lines that leaf i covers.
func (l *Leaves) span(i int) (from, to int) {
	from = l.anchor + i*leafLines
	return from, min(from+leafLines, l.doc.Facts.Lines)
}

// fill works out the first n leaves, apart from those it has.
func (l *Leaves) fill(n int) {
	have := len(l.sums)
	if n <= have {
		return
	}
	l.sums = append(l.sums, make([]digest, n-have)...)
	tasks := tasksFor(l.doc, n-have)
	l.doc.Parallel(tasks, func(r *text.Reader, task int) {
		first, end := share(n-have, tasks, task)
		start, _ := l.span(have + first)
		r.Seek(start)
		h := sha256.New()
		for i := have + first; i < have+end; i++ {
			from, to := l.span(i)
			leaf(&l.sums[i], h, r, to-from)
		}
	})
}

// leaf sets sum to the digest of the next n lines that r reads, each followed
// by an LF. h is any SHA-256.
func leaf(sum *digest, h hash.Hash, r *text.Reader, n int) {
	h.Reset()
	r.WriteLines(h, n)
	h.Sum(sum[:0])
}

// tasksFor is how many tasks to split n pieces of work on doc into. There are
// several for each core, because some take longer than others. A task covers a
// MiB or more on average, because two neighbours both read the chunk that they
// meet in.
func tasksFor(doc *text.Document, n int) int {
	return min(n, 8*runtime.GOMAXPROCS(0), 1+doc.Facts.Bytes>>20)
}

// share is the half-open range of n pieces of work that one task does, when
// they are split into that many tasks.
func share(n, tasks, task int) (from, to int) {
	return n * task / tasks, n * (task + 1) / tasks
}

// Window fingerprints the realign window that starts at a line, or at the end
// of the file. Each line of the window is a leaf.
func Window(doc *text.Document, line int) Fingerprint {
	r := doc.Reader()
	r.Seek(line)
	sums := make([]digest, min(WindowLines, doc.Facts.Lines-line))
	for i := range sums {
		leaf(&sums[i], sha256.New(), r, 1)
	}
	return window(sums)
}

// Find is the first line from a line on whose Window shows these three words,
// and whether there is one. The end of the file counts as a line.
func Find(doc *text.Document, from int, words [3]string) (line int, found bool) {
	lines := doc.Facts.Lines
	n := lines + 1 - from
	tasks := tasksFor(doc, n)
	var first atomic.Int64
	first.Store(int64(lines + 1))
	doc.Parallel(tasks, func(r *text.Reader, task int) {
		at, end := share(n, tasks, task)
		at, end = from+at, from+end
		r.Seek(at)
		h := sha256.New()
		// sums are the leaves of the window at line at.
		sums := make([]digest, 0, WindowLines)
		for ; at < end && int64(at) < first.Load(); at++ {
			for at+len(sums) < min(at+WindowLines, lines) {
				sums = append(sums, digest{})
				leaf(&sums[len(sums)-1], h, r, 1)
			}
			if window(sums).Words == words {
				// A task further on in the file can be the first to get here.
				for old := first.Load(); int64(at) < old; old = first.Load() {
					first.CompareAndSwap(old, int64(at))
				}
				return
			}
			sums = sums[:copy(sums, sums[min(1, len(sums)):])]
		}
	})
	line = int(first.Load())
	return line, line <= lines
}

// window fingerprints the leaves of a realign window. The window has fewer
// lines than others only where the file ends inside it. A search calls this
// for every line of the file, so it allocates nothing.
func window(sums []digest) Fingerprint {
	b := flag(name(make([]byte, 0, 128), "window"), len(sums) < WindowLines)
	for i := range sums {
		b = append(b, sums[i][:]...)
	}
	return show(sha256.Sum256(b))
}

// name appends the name of a kind of round to b, so that the same lines give
// different fingerprints in different kinds of round. The size in front of it
// says where it ends.
func name(b []byte, round string) []byte {
	b = binary.BigEndian.AppendUint64(b, uint64(len("gapdiff ")+len(round)))
	b = append(b, "gapdiff "...)
	return append(b, round...)
}

func flag(b []byte, set bool) []byte {
	if set {
		return append(b, 1)
	}
	return append(b, 0)
}

// show is the colour and the words for the first 36 bits of a digest.
func show(sum digest) Fingerprint {
	v := binary.BigEndian.Uint64(sum[:])
	return Fingerprint{
		Colour: Colour(v >> 61),
		Words: [3]string{
			words[v>>50&0x7FF],
			words[v>>39&0x7FF],
			words[v>>28&0x7FF],
		},
	}
}
