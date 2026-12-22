// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package text_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/text"
)

// chunk is the size of the pieces that a file is read and hashed in.
const chunk = 256 << 10

// plain is what a file holds, worked out from all of its bytes at once.
type plain struct {
	lines [][]byte
	facts text.Facts
	crlf  []text.Span
	sums  [][sha256.Size]byte
}

func plainOf(raw []byte) plain {
	var p plain
	for c := range slices.Chunk(raw, chunk) {
		p.sums = append(p.sums, sha256.Sum256(c))
	}
	body, bom := bytes.CutPrefix(raw, []byte("\xEF\xBB\xBF"))
	p.facts = text.Facts{BOM: bom, Bytes: len(raw), FinalNewline: bytes.HasSuffix(body, []byte("\n"))}
	pieces := bytes.Split(body, []byte("\n"))
	// The last piece is a line only if it holds something.
	if last := len(pieces) - 1; len(pieces[last]) == 0 {
		pieces = pieces[:last]
	} else {
		p.facts.LoneCR = bytes.HasSuffix(pieces[last], []byte("\r"))
	}
	lf, crlf := 0, 0
	for i, piece := range pieces {
		line, cr := bytes.CutSuffix(piece, []byte("\r"))
		p.lines = append(p.lines, line)
		switch {
		case i == len(pieces)-1 && !p.facts.FinalNewline:
		case !cr:
			lf++
		default:
			crlf++
			if n := len(p.crlf); n > 0 && p.crlf[n-1].End == i {
				p.crlf[n-1].End++
			} else {
				p.crlf = append(p.crlf, text.Span{Start: i, End: i + 1})
			}
		}
	}
	p.facts.Lines = len(p.lines)
	p.facts.LineEnding = map[[2]bool]text.LineEnding{
		{true, false}: text.LF, {false, true}: text.CRLF, {true, true}: text.Mixed,
	}[[2]bool{lf > 0, crlf > 0}]
	if p.facts.LineEnding != text.Mixed {
		p.crlf = nil
	}
	return p
}

// written is what WriteLines writes for lines: each one and an LF.
func written(lines [][]byte) []byte {
	var b []byte
	for _, l := range lines {
		b = append(append(b, l...), '\n')
	}
	return b
}

// next is what r writes for its next n lines.
func next(r *text.Reader, n int) []byte {
	var b bytes.Buffer
	r.WriteLines(&b, n)
	return b.Bytes()
}

func plainHead(line []byte, size int) text.Head {
	n := min(size, len(line))
	return text.Head{Text: line[:n], Blank: min(n, len(bytes.TrimRight(line, " \t")))}
}

// differences compares a document with what its file holds, on random ranges
// of lines, and says what is wrong.
func differences(rng *rand.Rand, doc *text.Document, want plain) error {
	if doc.Facts != want.facts {
		return fmt.Errorf("facts = %+v, want %+v", doc.Facts, want.facts)
	}
	if !slices.Equal(doc.CRLF, want.crlf) {
		return fmt.Errorf("CRLF lines = %v, want %v", doc.CRLF, want.crlf)
	}
	if !slices.Equal(slices.Collect(doc.Sums()), want.sums) {
		return errors.New("the checksums are not those of the chunks")
	}
	n := len(want.lines)
	r := doc.Reader()
	if !bytes.Equal(next(r, n), written(want.lines)) {
		return errors.New("the lines differ from a plain split")
	}
	for range 20 {
		from := rng.IntN(n + 1)
		to := from + rng.IntN(min(n-from, 40)+1)
		middle := from + rng.IntN(to-from+1)
		r.Seek(from)
		got := append(next(r, middle-from), next(r, to-middle)...)
		if !bytes.Equal(got, written(want.lines[from:to])) {
			return fmt.Errorf("lines %d to %d, read in two parts at %d, differ from a plain split", from, to, middle)
		}
		size := rng.IntN(400)
		for i, h := range doc.Heads(from, to, size) {
			if w := plainHead(want.lines[from+i], size); !bytes.Equal(h.Text, w.Text) || h.Blank != w.Blank {
				return fmt.Errorf("head of line %d with %d bytes = %.60q, blank from %d, want %.60q, blank from %d",
					from+i, size, h.Text, h.Blank, w.Text, w.Blank)
			}
		}
	}
	return doc.Err()
}

// The file is read in chunks of 256 KiB. Whatever stands at the edge of a
// chunk, the lines and the facts are those of the whole file.
func TestAFileReadsTheSameWhereverItsChunksEnd(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 256)) //nolint:gosec // G404: a fixed seed repeats the same ranges on every run.
	edges := []string{
		"\n", "\r\n", "\r", "\r\r\n", "\n\n\n", "\r\n\r\n\r\n", "\n\r\n\n", "\r\n\n\r\n", "a\rb", " \t\r\n", "\xEF\xBB\xBF\n",
	}
	long := strings.Repeat("x", 5000)
	fillers := map[string]string{
		"one line": "x", "blanks": " ", "LF": long + "\n", "CRLF": long + "\r\n",
	}
	for name, filler := range fillers {
		fill := func(n int) []byte { return bytes.Repeat([]byte(filler), n/len(filler)+1)[:n] }
		for _, edge := range edges {
			for before := range len(edge) + 1 {
				for _, start := range []string{"", "\xEF\xBB\xBF"} {
					head := append([]byte(start), fill(chunk-before-len(start))...)
					head = append(head, edge...)
					for _, end := range []string{"", "tail\n", string(fill(chunk-len(edge)+before)) + edge} {
						raw := append(slices.Clone(head), end...)
						if err := differences(rng, text.Load(raw), plainOf(raw)); err != nil {
							t.Fatalf("%s, then %q with %d bytes of it before the edge of the chunk, BOM %v, then %d bytes: %v",
								name, edge, before, start != "", len(end), err)
						}
					}
				}
			}
		}
	}
}

func TestPropertyALargeFileReadsLikeAPlainSplit(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 256)) //nolint:gosec // G404: a fixed seed repeats the same files on every run.
	for c := range 40 {
		var raw []byte
		longest := []int{3, 100, 100_000, 700_000}[c%4]
		ends := [][]string{{"\n"}, {"\r\n"}, {"\n", "\r\n"}, {"\n", "\n", "\r\r\n", "\r"}}[rng.IntN(4)]
		for size := rng.IntN(4 * chunk); len(raw) < size; {
			raw = append(raw, bytes.Repeat([]byte{"xy \t"[rng.IntN(4)]}, rng.IntN(longest))...)
			raw = append(raw, bytes.Repeat([]byte(" "), rng.IntN(3))...)
			raw = append(raw, ends[rng.IntN(len(ends))]...)
		}
		if err := differences(rng, text.Load(raw), plainOf(raw)); err != nil {
			t.Fatalf("case %d, %d bytes: %v", c, len(raw), err)
		}
	}
}

// bytesAt is a file whose bytes a function works out, so that a test can
// have a large one. It counts the bytes that were read.
type bytesAt struct {
	size int64
	fill func(p []byte, at int64)
	read int
}

func (f *bytesAt) ReadAt(p []byte, at int64) (int, error) {
	n := int(max(0, min(int64(len(p)), f.size-at)))
	f.fill(p[:n], at)
	f.read += n
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func every(c byte) func([]byte, int64) {
	return func(p []byte, _ int64) {
		for i := range p {
			p[i] = c
		}
	}
}

func allocated(f func()) int {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return int(after.TotalAlloc - before.TotalAlloc) //nolint:gosec // G115: a test allocates far less than 2^63 bytes.
}

// A file can be one line, or nothing but line breaks. Neither may take memory
// for each byte or for each line.
func TestMemoryDoesNotGrowWithTheFile(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1)) // One core, so that the reads can be counted.
	const size = 64 << 20
	for name, c := range map[string]byte{"one line": 'x', "blanks": ' ', "empty lines": '\n', "CR": '\r'} {
		f := &bytesAt{size: size, fill: every(c)}
		var doc *text.Document
		if got := allocated(func() {
			var err error
			if doc, err = text.Open(f, size); err != nil {
				t.Fatal(err)
			}
		}); got > 2*chunk {
			t.Errorf("%s: Open of 64 MiB allocates %d bytes, want at most two chunks", name, got)
		}
		if got := allocated(func() { doc.Reader().WriteLines(io.Discard, doc.Facts.Lines) }); got > 2*chunk {
			t.Errorf("%s: reading every line allocates %d bytes, want at most two chunks", name, got)
		}
		f.read = 0
		if got := allocated(func() { doc.Heads(0, min(doc.Facts.Lines, 60), 1000) }); got > 2*chunk {
			t.Errorf("%s: 60 heads allocate %d bytes, want at most two chunks", name, got)
		}
		if f.read > 8*chunk {
			t.Errorf("%s: 60 heads read %d chunks, want at most 8", name, f.read/chunk)
		}
	}
}

// A file that switches between LF and CRLF on every line needs 16 bytes for
// each run of CRLF lines. Putting the runs of all chunks together must not
// need several times that again.
func TestMemoryForMixedLineEndings(t *testing.T) {
	const runs = 2_000_000
	raw := bytes.Repeat([]byte("a\nb\r\n"), runs)
	var doc *text.Document
	got := allocated(func() { doc = text.Load(raw) })
	if len(doc.CRLF) != runs {
		t.Fatalf("%d runs of CRLF lines, want %d", len(doc.CRLF), runs)
	}
	if got > 128*runs {
		t.Errorf("Open allocates %d bytes for each run, want at most 128", got/runs)
	}
	t.Logf("%d bytes for each run", got/runs)
}

func numbered(n int) []byte {
	var b bytes.Buffer
	for i := range n {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.Bytes()
}

// A read after Open must never pass off other bytes as the file's, whatever
// they are, and one such read spoils the document for good.
func TestAChangedFileIsAnErrorThatStays(t *testing.T) {
	const changed = "the file changed while gapdiff ran"
	for _, at := range []int{0, 7, chunk - 1, chunk, 3 * chunk} {
		raw := numbered(100_000)
		doc := text.Load(raw)
		doc.Reader().WriteLines(io.Discard, doc.Facts.Lines)
		if err := doc.Err(); err != nil {
			t.Fatalf("the file has not changed yet: %v", err)
		}
		raw[at] ^= 1
		if err := doc.Err(); err != nil {
			t.Fatalf("no read has met the change yet: %v", err)
		}
		doc.Reader().WriteLines(io.Discard, doc.Facts.Lines)
		if err := doc.Err(); err == nil || err.Error() != changed {
			t.Errorf("byte %d changed: error %v, want %q", at, err, changed)
		}
		raw[at] ^= 1
		doc.Heads(0, 10, 100)
		if doc.Err() == nil {
			t.Errorf("byte %d changed back: the error is gone", at)
		}
	}
}

func TestEveryWayToReadALineMeetsAChange(t *testing.T) {
	for name, read := range map[string]func(*text.Document){
		"Seek":       func(d *text.Document) { d.Reader().Seek(50_000) },
		"WriteLines": func(d *text.Document) { d.Reader().WriteLines(io.Discard, d.Facts.Lines) },
		"Heads":      func(d *text.Document) { d.Heads(49_990, 50_010, 100) },
		"Parallel": func(d *text.Document) {
			d.Parallel(100, func(r *text.Reader, task int) {
				r.Seek(task * 1000)
				r.WriteLines(io.Discard, 1000)
			})
		},
	} {
		for change, garbage := range map[string]func([]byte){
			"every byte": func(b []byte) { clear(b) },
			"no LF left": func(b []byte) { copy(b, bytes.ReplaceAll(b, []byte("\n"), []byte(" "))) },
			"only LFs":   func(b []byte) { copy(b, bytes.Repeat([]byte("\n"), len(b))) },
		} {
			raw := numbered(100_000)
			doc := text.Load(raw)
			garbage(raw)
			read(doc)
			if doc.Err() == nil {
				t.Errorf("%s does not notice that the file changed (%s)", name, change)
			}
		}
	}
}

// failing is a file that works until it breaks.
type failing struct {
	io.ReaderAt
	err error
}

func (f *failing) ReadAt(p []byte, at int64) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	return f.ReaderAt.ReadAt(p, at)
}

func TestAFailedReadIsTheErrorOfTheDocument(t *testing.T) {
	raw := numbered(1000)
	broken := errors.New("input/output error")
	if _, err := text.Open(&failing{bytes.NewReader(raw), broken}, int64(len(raw))); !errors.Is(err, broken) {
		t.Errorf("Open: error %v, want %v", err, broken)
	}
	f := &failing{bytes.NewReader(raw), nil}
	doc, err := text.Open(f, int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	f.err = broken
	doc.Heads(0, 10, 100)
	if !errors.Is(doc.Err(), broken) {
		t.Errorf("a later read: error %v, want %v", doc.Err(), broken)
	}
}

// The size is the one the file had when it was opened. Linux gives 4096 for
// a file in /sys that holds less, so a short file is not an error.
func TestOpenTakesTheFileAtTheSizeItIsGiven(t *testing.T) {
	raw := numbered(100_000)
	for name, size := range map[string]int{
		"the file grew":             chunk + 100,
		"the file grew from 1 byte": 1,
		"unchanged":                 len(raw),
		"the file shrank":           len(raw) + 4096,
		"the file shrank by chunks": len(raw) + 5*chunk,
	} {
		doc, err := text.Open(bytes.NewReader(raw), int64(size))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		rng := rand.New(rand.NewPCG(5, 256)) //nolint:gosec // G404: a fixed seed repeats the same ranges on every run.
		if err := differences(rng, doc, plainOf(raw[:min(size, len(raw))])); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// shrinking gives an empty chunk in the middle of the file, as a file does
// that is cut and written again while Open reads it.
type shrinking struct{ io.ReaderAt }

func (f shrinking) ReadAt(p []byte, at int64) (int, error) {
	if at == chunk {
		return 0, io.EOF
	}
	return f.ReaderAt.ReadAt(p, at)
}

func TestOpenRefusesAFileWithAHole(t *testing.T) {
	raw := numbered(100_000)
	if _, err := text.Open(shrinking{bytes.NewReader(raw)}, int64(len(raw))); err == nil {
		t.Error("Open takes a file that lost a chunk while it was read")
	}
}

func TestReadingOutsideTheFilePanics(t *testing.T) {
	doc := text.Load([]byte("a\nb"))
	for name, read := range map[string]func(r *text.Reader){
		"a line before the first": func(r *text.Reader) { r.Seek(-1) },
		"a line after the end":    func(r *text.Reader) { r.Seek(3) },
		"three of two lines":      func(r *text.Reader) { r.WriteLines(io.Discard, 3) },
		"one line at the end":     func(r *text.Reader) { r.Seek(2); r.WriteLines(io.Discard, 1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			read(doc.Reader())
		}()
	}
}

func BenchmarkOpen(b *testing.B) {
	for name, line := range map[string]string{
		"LF":   "service.123.option = some value of ordinary length\n",
		"CRLF": "service.123.option = some value of ordinary length\r\n",
	} {
		b.Run(name, func(b *testing.B) {
			raw := []byte(strings.Repeat(line, 2_000_000))
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := text.Open(bytes.NewReader(raw), int64(len(raw))); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
