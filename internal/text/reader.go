// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package text

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"iter"
	"sort"
)

// Err is the first error that a read after Open met, such as a file that no
// longer holds the bytes that Open read. It never goes away. Whatever was
// worked out from the document is worthless once Err is not nil, so ask for
// it after the work and before anyone sees the result.
func (d *Document) Err() error {
	if err := d.err.Load(); err != nil {
		return *err
	}
	return nil
}

func (d *Document) fail(err error) { d.err.CompareAndSwap(nil, &err) }

// size is the size of chunk i.
func (d *Document) size(i int) int { return min(d.Facts.Bytes-i*chunkSize, chunkSize) }

// read reads chunk i again into buf. Every read after Open comes through
// here. If the chunk is not the one that Open read, the document has an error
// from then on, and buf holds anything.
func (d *Document) read(i int, buf []byte) {
	if d.Err() != nil {
		return
	}
	b := buf[:d.size(i)]
	n, err := d.file.ReadAt(b, int64(i)*chunkSize)
	switch {
	case n < len(b) && err != nil && !errors.Is(err, io.EOF):
		d.fail(err)
	case n < len(b) || maphash.Bytes(d.seed, b) != d.chunks[i].check:
		d.fail(errChanged)
	}
}

// Sums yields the SHA-256 of each chunk of the file.
func (d *Document) Sums() iter.Seq[[sha256.Size]byte] {
	return func(yield func([sha256.Size]byte) bool) {
		for i := range d.chunks {
			if !yield(d.chunks[i].sum) {
				return
			}
		}
	}
}

// Reader reads the lines of a document in order. It holds one chunk of the
// file and never a whole line, because a line can be as long as the file. One
// goroutine uses a Reader, and a document can have many.
type Reader struct {
	doc *Document
	buf []byte
	// loaded is the chunk in buf, or -1.
	loaded int
	// line is the next line to read, and at is where it starts in the file.
	line, at int
}

// Reader is a new Reader at line 0.
func (d *Document) Reader() *Reader {
	return d.reader(make([]byte, min(d.Facts.Bytes, chunkSize)))
}

func (d *Document) reader(buf []byte) *Reader {
	return &Reader{doc: d, buf: buf, loaded: -1, at: d.bom()}
}

// Parallel calls do once for every task from 0 to tasks-1, on every core,
// each time with a new Reader. It starts the tasks in order.
func (d *Document) Parallel(tasks int, do func(r *Reader, task int)) {
	parallel(tasks, min(d.Facts.Bytes, chunkSize), func(buf []byte, task int) {
		do(d.reader(buf), task)
	})
}

// Seek makes line the next line to read. Like a slice expression, it panics
// on a line outside the file. The number of lines is the end of the file.
func (r *Reader) Seek(line int) {
	if line < 0 || line > r.doc.Facts.Lines {
		panic(fmt.Sprintf("text: line %d of %d", line, r.doc.Facts.Lines))
	}
	r.line, r.at = line, r.start(line)
}

// start is where line starts in the file.
func (r *Reader) start(line int) int {
	d := r.doc
	switch line {
	case 0:
		return d.bom()
	case d.Facts.Lines:
		return d.Facts.Bytes
	}
	// The line starts after as many LFs as there are lines before it. The last
	// chunk with fewer LFs before it holds the last of them.
	i := sort.Search(len(d.chunks), func(i int) bool { return d.chunks[i].before >= line }) - 1
	n, _ := pastLF(r.from(i*chunkSize), line-d.chunks[i].before)
	return i*chunkSize + n
}

// from is the file from offset at to the end of the chunk that holds it.
func (r *Reader) from(at int) []byte {
	i := at / chunkSize
	if i != r.loaded {
		r.doc.read(i, r.buf)
		r.loaded = i
	}
	return r.buf[at-i*chunkSize : r.doc.size(i)]
}

// pastLF is the size of the start of b that holds its first n LFs, or of all
// of b if it has fewer, and how many LFs that is.
func pastLF(b []byte, n int) (size, lfs int) {
	// Counting the LFs of a block is faster than finding each of them.
	const block = 4096
	for n > 64 && len(b)-size > block {
		c := bytes.Count(b[size:size+block], lf)
		if lfs+c >= n {
			break
		}
		size += block
		lfs += c
	}
	for lfs < n {
		i := bytes.IndexByte(b[size:], '\n')
		if i < 0 {
			return len(b), lfs
		}
		size += i + 1
		lfs++
	}
	return size, lfs
}

// WriteLines reads the next n lines and writes each of them to w, followed by
// an LF. No line holds an LF, so different lines give different bytes. Like
// Seek, it panics past the end of the file. It stops early when the document
// has an error. w is a hash or a buffer, whose Write does not fail.
func (r *Reader) WriteLines(w io.Writer, n int) {
	f := &r.doc.Facts
	if n < 0 || n > f.Lines-r.line {
		panic(fmt.Sprintf("text: lines %d to %d of %d", r.line, r.line+n, f.Lines))
	}
	r.line += n
	// held says that the bytes so far end in a CR that is not written yet,
	// because the next chunk says whether it is a part of a CRLF.
	held := false
	for n > 0 && r.doc.Err() == nil {
		if r.at == f.Bytes {
			// Only the last line can end without an LF, and it loses a CR at
			// its end like every other line.
			_, _ = w.Write(lf)
			return
		}
		b := r.from(r.at)
		size, lfs := pastLF(b, n)
		b = b[:size]
		r.at += size
		n -= lfs

		if held && b[0] != '\n' {
			_, _ = w.Write(cr)
		}
		if held = b[size-1] == '\r'; held {
			b = b[:size-1]
		}
		for i := bytes.Index(b, crlf); i >= 0; i = bytes.Index(b, crlf) {
			_, _ = w.Write(b[:i])
			b = b[i+1:]
		}
		_, _ = w.Write(b)
	}
}

// Head is as much of a line as a screen can show.
type Head struct {
	// Text is the start of the line.
	Text []byte
	// Blank is where in Text the spaces and tabs at the end of the line
	// begin, or the size of Text if they begin after it.
	Blank int
}

// Heads are the heads of the lines from a line up to another, each with at
// most size bytes of text. It reads only a few chunks for each line, however
// long the lines are.
func (d *Document) Heads(from, to, size int) []Head {
	heads := make([]Head, to-from)
	r := d.Reader()
	r.Seek(from)
	for i := range heads {
		end := r.end()
		if d.Err() != nil {
			// The end comes from a chunk that changed, and can be anywhere.
			return heads
		}
		heads[i] = r.head(end, size)
		r.line, r.at = r.line+1, end
	}
	return heads
}

// end is where the next line to read ends, with its line break.
func (r *Reader) end() int {
	if i := bytes.IndexByte(r.from(r.at), '\n'); i >= 0 {
		return r.at + i + 1
	}
	return r.start(r.line + 1)
}

// head is the head of the next line to read, which ends at end.
func (r *Reader) head(end, size int) Head {
	for _, c := range []byte("\n\r") {
		if end > r.at && r.from(end - 1)[0] == c {
			end--
		}
	}
	h := Head{Text: make([]byte, min(size, end-r.at))}
	at := r.at
	for rest := h.Text; len(rest) > 0; {
		n := copy(rest, r.from(at))
		rest = rest[n:]
		at += n
	}
	h.Blank = len(h.Text)
	if r.blank(at, end) {
		h.Blank = len(bytes.TrimRight(h.Text, " \t"))
	}
	return h
}

// blank says whether the file holds only spaces and tabs between two offsets.
func (r *Reader) blank(from, to int) bool {
	for from < to {
		i := from / chunkSize
		end := min(to, (i+1)*chunkSize)
		if !r.doc.chunks[i].blank && blanks(r.from(from)[:end-from]) < end-from {
			return false
		}
		from = end
	}
	return true
}
