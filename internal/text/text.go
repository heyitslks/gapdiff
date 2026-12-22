// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package text reads a file as the lines gapdiff compares, and records the
// format facts that the line comparison ignores. The lines stay in the file:
// Open reads it once and keeps a few numbers for each chunk, and a Reader
// reads single chunks again.
package text

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"iter"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// LineEnding is the line break a file's lines end in.
type LineEnding int

// NoLineEnding means no line ends in a line break, and Mixed means some end
// in LF and some in CRLF.
const (
	NoLineEnding LineEnding = iota
	LF
	CRLF
	Mixed
)

func (e LineEnding) String() string {
	switch e {
	case LF:
		return "LF"
	case CRLF:
		return "CRLF"
	case Mixed:
		return "mixed LF and CRLF"
	default:
		return "none"
	}
}

// Facts describe a file's format and size, the things a line comparison
// ignores.
type Facts struct {
	LineEnding   LineEnding
	FinalNewline bool
	// LoneCR says that the last line has no LF and ends in a CR. Load
	// strips that CR like the CR of a CRLF.
	LoneCR bool
	BOM    bool
	Bytes  int
	Lines  int
}

// Span is a half-open range of line indexes.
type Span struct {
	Start, End int
}

// Lines are the lines of a file, without their line breaks. They alias the
// file. A slice for each line would need 24 bytes per line, many times the
// size of a file of short lines, so Lines keeps one byte per line and the
// place of every 64th line.
type Lines struct {
	body []byte
	// sizes holds the size of each line with its line break, or longLine for
	// a line of that size or more.
	sizes []uint8
	// marks[i] is the offset in body of line i*markEvery.
	marks []int
}

const (
	longLine  = 255
	markEvery = 64
)

// Len is the number of lines.
func (l Lines) Len() int { return len(l.sizes) }

// At is line i.
func (l Lines) At(i int) []byte {
	var at []byte
	for line := range l.Range(i, i+1) {
		at = line
	}
	return at
}

// Range yields the half-open range of lines between two line indexes. Like a
// slice expression, it panics on a range outside the file.
func (l Lines) Range(from, to int) iter.Seq[[]byte] {
	if from < 0 || from > to || to > l.Len() {
		panic(fmt.Sprintf("text: lines %d to %d of %d", from, to, l.Len()))
	}
	return func(yield func([]byte) bool) {
		if from == to {
			return
		}
		rest := l.body[l.marks[from/markEvery]:]
		for i := from - from%markEvery; i < to; i++ {
			size := int(l.sizes[i])
			if size == longLine {
				size = lineSize(rest)
			}
			line := bytes.TrimSuffix(rest[:size], []byte{'\n'})
			if i >= from && !yield(bytes.TrimSuffix(line, []byte{'\r'})) {
				return
			}
			rest = rest[size:]
		}
	}
}

// lineSize is the size of the first line of rest with its LF, if it has one.
func lineSize(rest []byte) int {
	if i := bytes.IndexByte(rest, '\n'); i >= 0 {
		return i + 1
	}
	return len(rest)
}

// Document is a file split into normalised lines. A line does not hold its
// line break, nor one CR before it.
type Document struct {
	Raw   []byte
	Lines Lines
	Facts Facts
	// CRLF holds the lines that end in CRLF, in order, when the line ending
	// is Mixed. The lines, the facts and CRLF together determine the bytes, so
	// two files with the same lines and different bytes differ in one of them.
	CRLF []Span

	file   io.ReaderAt
	chunks []chunk
	seed   maphash.Seed
	err    atomic.Pointer[error]
}

// chunkSize is how much of the file is read at once. Step 1 hashes the
// SHA-256 of each chunk, so another size changes every fingerprint of that
// step.
const chunkSize = 256 << 10

// chunk is what a Document keeps of chunkSize bytes of the file, or of the
// shorter rest at its end.
type chunk struct {
	sum [sha256.Size]byte
	// check is another hash of the same bytes, one that is much faster than
	// SHA-256. Every later read of the chunk must match it.
	check uint64
	// before is the number of LFs in the file before this chunk.
	before int
	// blank says that the chunk holds only spaces and tabs.
	blank bool
}

var (
	lf      = []byte{'\n'}
	cr      = []byte{'\r'}
	crlf    = []byte{'\r', '\n'}
	utf8BOM = []byte{0xEF, 0xBB, 0xBF}
)

// errChanged is the error of a document whose file no longer holds the bytes
// that Open read.
var errChanged = errors.New("the file changed while gapdiff ran")

// Open reads the first size bytes of file, or all of it if it is shorter, on
// every core. The document reads parts of file again later, so file must stay
// open for as long as the document is in use.
func Open(file io.ReaderAt, size int64) (*Document, error) {
	d := &Document{
		file:   file,
		chunks: make([]chunk, (size+chunkSize-1)/chunkSize),
		seed:   maphash.MakeSeed(),
	}
	// part is what the pass finds in a chunk on its own. Line numbers count
	// from the first LF in the chunk.
	type part struct {
		size, lfs   int
		first, last byte
		crlf        []Span
	}
	parts := make([]part, len(d.chunks))
	parallel(len(parts), int(min(size, chunkSize)), func(buf []byte, i int) {
		at := int64(i) * chunkSize
		n, err := file.ReadAt(buf[:min(size-at, chunkSize)], at)
		if err != nil && !errors.Is(err, io.EOF) {
			d.fail(err)
		}
		if n == 0 {
			return
		}
		b := buf[:n]
		parts[i] = part{size: n, lfs: bytes.Count(b, lf), first: b[0], last: b[n-1], crlf: crlfRuns(b)}
		d.chunks[i] = chunk{sum: sha256.Sum256(b), check: maphash.Bytes(d.seed, b), blank: blanks(b) == n}
		if i == 0 {
			d.Facts.BOM = bytes.HasPrefix(b, utf8BOM)
		}
	})
	if err := d.Err(); err != nil {
		return nil, err
	}

	f := &d.Facts
	lfs, crlfs := 0, 0
	var last byte
	for i, p := range parts {
		if p.size == 0 {
			continue
		}
		if f.Bytes != i*chunkSize {
			// A chunk before this one was short, so the file was cut and then
			// grew during the pass.
			return nil, errChanged
		}
		d.chunks[i].before = lfs
		if last == '\r' && p.first == '\n' {
			p.crlf = slices.Insert(p.crlf, 0, Span{0, 1})
		}
		for _, s := range p.crlf {
			crlfs += s.End - s.Start
			d.CRLF = addRun(d.CRLF, Span{lfs + s.Start, lfs + s.End})
		}
		f.Bytes += p.size
		lfs += p.lfs
		last = p.last
	}
	d.chunks = d.chunks[:(f.Bytes+chunkSize-1)/chunkSize]

	f.Lines = lfs
	if f.Bytes > d.bom() {
		f.FinalNewline = last == '\n'
		f.LoneCR = last == '\r'
		if !f.FinalNewline {
			f.Lines++
		}
	}
	switch {
	case crlfs > 0 && crlfs < lfs:
		f.LineEnding = Mixed
	case crlfs > 0:
		f.LineEnding = CRLF
	case lfs > 0:
		f.LineEnding = LF
	}
	if f.LineEnding != Mixed {
		d.CRLF = nil
	}
	return d, nil
}

// parallel calls do once for every task from 0 to tasks-1, on every core.
// Each core has one buffer of size bytes, which its calls of do share.
func parallel(tasks, size int, do func(buf []byte, task int)) {
	var next atomic.Int64
	work := func() {
		buf := make([]byte, size)
		for task := int(next.Add(1)) - 1; task < tasks; task = int(next.Add(1)) - 1 {
			do(buf, task)
		}
	}
	// The caller works too, so a small file starts no goroutine.
	var others sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), tasks) - 1 {
		others.Go(work)
	}
	work()
	others.Wait()
}

// crlfRuns are the runs of lines in b that end in CRLF. Line 0 ends at the
// first LF. An LF at the start of b is not one of them, because the CR before
// it would be in the chunk before.
func crlfRuns(b []byte) []Span {
	if !bytes.Contains(b, crlf) {
		return nil
	}
	var runs []Span
	line := 0
	for at := 0; ; line++ {
		i := bytes.IndexByte(b[at:], '\n')
		if i < 0 {
			return runs
		}
		at += i + 1
		if at > 1 && b[at-2] == '\r' {
			runs = addRun(runs, Span{line, line + 1})
		}
	}
}

// addRun adds s after runs, or makes it part of the last run if that ends
// where s starts.
func addRun(runs []Span, s Span) []Span {
	if last := len(runs) - 1; last >= 0 && runs[last].End == s.Start {
		runs[last].End = s.End
		return runs
	}
	return append(runs, s)
}

// blanks is the number of spaces and tabs that b starts with.
func blanks(b []byte) int {
	for i, c := range b {
		if c != ' ' && c != '\t' {
			return i
		}
	}
	return len(b)
}

// bom is the size of the file's BOM, which is where line 0 starts.
func (d *Document) bom() int {
	if d.Facts.BOM {
		return len(utf8BOM)
	}
	return 0
}

// Load is Open of a file that is already in memory.
func Load(raw []byte) *Document {
	d, _ := Open(bytes.NewReader(raw), int64(len(raw))) // Reading memory does not fail.
	d.Raw = raw
	body := raw[d.bom():]
	lines := Lines{body: body}
	if n := d.Facts.Lines; n > 0 {
		lines.sizes = make([]uint8, 0, n)
		lines.marks = make([]int, 0, n/markEvery+1)
	}
	for rest := body; len(rest) > 0; {
		size := lineSize(rest)
		if lines.Len()%markEvery == 0 {
			lines.marks = append(lines.marks, len(body)-len(rest))
		}
		lines.sizes = append(lines.sizes, uint8(min(size, longLine))) //nolint:gosec // G115: longLine fits.
		rest = rest[size:]
	}
	d.Lines = lines
	return d
}
