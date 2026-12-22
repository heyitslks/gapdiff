// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

//go:build exhaustive

package session_test

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// The exhaustive check drives two real sessions over every pair of files in a
// stated scope and over every choice two people could make while realigning.
// .claude/skills/prove-session/SKILL.md names each property (P0 to P8) and
// says how to read a failure.

const exStepCap = 400

type exViolation struct {
	property string
	detail   string
}

type exPair struct {
	rawA, rawB []byte
	a, b       *session.Session
	docA, docB *text.Document
	seen       map[exSeenKey]string
	trail      []string
	runs       int
	maxStep    int
}

type exSeenKey struct {
	kind session.Kind
	fp   fingerprint.Fingerprint
}

var exKinds = map[session.Kind]string{session.Bytes: "bytes", session.Rest: "rest", session.Search: "search", session.Realign: "realign", session.Done: "result"}

var exOutcomes = map[session.Outcome]string{session.Identical: "identical", session.FormatOnly: "format only", session.Differs: "differs"}

var exVerdicts = map[session.Verdict]string{session.Same: "s", session.Different: "d"}

func exFailf(property, format string, args ...any) {
	panic(exViolation{property, fmt.Sprintf(format, args...)})
}

func (p *exPair) notef(format string, args ...any) {
	p.trail = append(p.trail, fmt.Sprintf(format, args...))
}

// content is what a prompt's fingerprint must stand for, taken from the
// document and the range the prompt reports.
func exContent(doc *text.Document, pr session.Prompt) string {
	if pr.Kind == session.Bytes {
		return "bytes:" + string(doc.Raw)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "cut=%v", pr.Cut)
	for l := range doc.Lines.Range(pr.From, pr.To) {
		fmt.Fprintf(&b, "|%d:%s", len(l), l)
	}
	return b.String()
}

func (p *exPair) see(doc *text.Document, pr session.Prompt) {
	if pr.Kind == session.Done {
		return
	}
	if pr.From < 0 || pr.From > pr.To || pr.To > doc.Lines.Len() {
		exFailf("P7", "prompt covers lines %d to %d of a %d-line file", pr.From, pr.To, doc.Lines.Len())
	}
	k, c := exSeenKey{pr.Kind, pr.Fingerprint}, exContent(doc, pr)
	if old, ok := p.seen[k]; ok && old != c {
		exFailf("P0", "two different contents show %s: %q and %q", pr.Fingerprint, old, c)
	}
	p.seen[k] = c
}

func exLine(doc *text.Document, i int) (string, bool) {
	if i >= doc.Lines.Len() {
		return "", false
	}
	return string(doc.Lines.At(i)), true
}

func exLines(doc *text.Document, from, to int) [][]byte {
	return slices.Collect(doc.Lines.Range(from, to))
}

func exEqualLines(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func exMoveTo(s *session.Session, start, cursor int) {
	s.Move(-1 << 30)
	s.Move(cursor - start)
}

// explore plays the pair from its current step to every reachable result.
func (p *exPair) explore(anchorA, anchorB int) {
	for {
		pa, pb := p.a.Prompt(), p.b.Prompt()
		if pa.Kind != pb.Kind || pa.Step != pb.Step {
			exFailf("P1", "side A is at step %d in a %s round, side B at step %d in a %s round", pa.Step, exKinds[pa.Kind], pb.Step, exKinds[pb.Kind])
		}
		if pa.Step > exStepCap {
			exFailf("P2", "still running at step %d", pa.Step)
		}
		p.see(p.docA, pa)
		p.see(p.docB, pb)

		switch pa.Kind {
		case session.Done:
			p.checkDone(pa, pb)
			return
		case session.Realign:
			p.realign(pa, pb, anchorA, anchorB)
			return
		case session.Rest:
			anchorA, anchorB = pa.From, pb.From
		case session.Bytes, session.Search:
			// Answered below.
		}
		v := session.Different
		if pa.Fingerprint == pb.Fingerprint {
			v = session.Same
		}
		p.notef("step %d, %s round: A shows lines %d to %d, B shows lines %d to %d, both press %s", pa.Step, exKinds[pa.Kind], pa.From+1, pa.To, pb.From+1, pb.To, exVerdicts[v])
		p.a.Answer(v)
		p.b.Answer(v)
	}
}

func (p *exPair) realign(pa, pb session.Prompt, anchorA, anchorB int) {
	d := pa.Start - anchorA
	if pb.Start-anchorB != d {
		exFailf("P3", "search stopped %d lines after the anchor on side A and %d on side B", d, pb.Start-anchorB)
	}
	if !exEqualLines(exLines(p.docA, anchorA, pa.Start), exLines(p.docB, anchorB, pb.Start)) {
		exFailf("P3", "search skipped a difference before A line %d, B line %d", pa.Start+1, pb.Start+1)
	}
	la, okA := exLine(p.docA, pa.Start)
	lb, okB := exLine(p.docB, pb.Start)
	if okA == okB && la == lb {
		exFailf("P3", "search stopped at A line %d, B line %d, which do not differ", pa.Start+1, pb.Start+1)
	}

	step := pa.Step
	// A person can only put the cursor where the j key takes it, so the
	// reachable cursors are found by pressing j until the screen stops moving.
	windows := func(s *session.Session, doc *text.Document) []fingerprint.Fingerprint {
		var fps []fingerprint.Fingerprint
		s.Move(-1 << 30)
		for at := -1; ; s.Move(1) {
			pr := s.Prompt()
			if pr.Step != step || pr.Kind != session.Realign {
				exFailf("P7", "moving the cursor changed the step to %d", pr.Step)
			}
			if pr.From == at {
				return fps
			}
			at = pr.From
			p.see(doc, pr)
			fps = append(fps, pr.Fingerprint)
		}
	}
	fa, fb := windows(p.a, p.docA), windows(p.b, p.docB)

	choices := 0
	for i, x := range fa {
		for j, y := range fb {
			if x != y {
				continue
			}
			choices++
			exMoveTo(p.a, pa.Start, pa.Start+i)
			exMoveTo(p.b, pb.Start, pb.Start+j)
			beforeA, beforeB := p.a.Prompt(), p.b.Prompt()
			mark := len(p.trail)
			p.notef("step %d: realign, A cursor at line %d, B cursor at line %d, both press s", step, pa.Start+i+1, pb.Start+j+1)
			p.a.Answer(session.Same)
			p.b.Answer(session.Same)
			p.explore(anchorA, anchorB)
			for p.a.Prompt().Step > step {
				p.a.Undo()
			}
			for p.b.Prompt().Step > step {
				p.b.Undo()
			}
			if !reflect.DeepEqual(p.a.Prompt(), beforeA) || !reflect.DeepEqual(p.b.Prompt(), beforeB) {
				exFailf("P6", "undo back to step %d did not restore the screen", step)
			}
			p.trail = p.trail[:mark]
		}
	}
	if choices == 0 {
		exFailf("P5", "no cursor pair makes the screens match at step %d", step)
	}
	// Each check reads all of B's lines, so a long file gets it only for the
	// cursors near the first differing line and near the end.
	for i, x := range fa {
		if i < 4 || i >= len(fa)-4 {
			p.checkFind(x.Words, fb, pb, pa.Start+i)
		}
	}
}

// checkFind types the words at A's cursor on side B. fb holds B's
// fingerprints from its first differing line on.
func (p *exPair) checkFind(words [3]string, fb []fingerprint.Fingerprint, pb session.Prompt, cursorA int) {
	first := slices.IndexFunc(fb, func(fp fingerprint.Fingerprint) bool { return fp.Words == words })
	// The cursor starts at the end of the file, and stays there without a match.
	want := pb.Start + first
	if first < 0 {
		want = pb.Start + len(fb) - 1
	}
	exMoveTo(p.b, pb.Start, pb.Start+len(fb)-1)
	found := p.b.Find(words)
	if at := p.b.Prompt(); found != (first >= 0) || at.From != want || at.Step != pb.Step {
		exFailf("P8", "typing the words at A line %d leaves the B cursor at line %d of step %d, found %v, want line %d of step %d, found %v", cursorA+1, at.From+1, at.Step, found, want+1, pb.Step, first >= 0)
	}
}

func (p *exPair) checkDone(pa, pb session.Prompt) {
	p.runs++
	p.maxStep = max(p.maxStep, pa.Step)
	want := session.Differs
	switch {
	case bytes.Equal(p.rawA, p.rawB):
		want = session.Identical
	case exEqualLines(exLines(p.docA, 0, p.docA.Lines.Len()), exLines(p.docB, 0, p.docB.Lines.Len())):
		want = session.FormatOnly
	}
	if pa.Outcome != want || pb.Outcome != want {
		exFailf("P3", "result is %q on side A and %q on side B, the files call for %q", exOutcomes[pa.Outcome], exOutcomes[pb.Outcome], exOutcomes[want])
	}
	if want != session.Differs {
		if len(pa.Hunks)+len(pb.Hunks) != 0 {
			exFailf("P4", "result %q lists differing places", exOutcomes[want])
		}
		return
	}
	if len(pa.Hunks) != len(pb.Hunks) || len(pa.Hunks) == 0 {
		exFailf("P4", "side A lists %d places, side B lists %d", len(pa.Hunks), len(pb.Hunks))
	}
	posA, posB := 0, 0
	for i := range pa.Hunks {
		ha, hb := pa.Hunks[i], pb.Hunks[i]
		if ha.Start < posA || ha.End < ha.Start || ha.End > p.docA.Lines.Len() ||
			hb.Start < posB || hb.End < hb.Start || hb.End > p.docB.Lines.Len() {
			exFailf("P4", "place %d is out of order or out of range: A %v, B %v", i+1, ha, hb)
		}
		if ha.Start == ha.End && hb.Start == hb.End {
			exFailf("P4", "place %d is empty on both sides", i+1)
		}
		if !exEqualLines(exLines(p.docA, posA, ha.Start), exLines(p.docB, posB, hb.Start)) {
			exFailf("P4", "lines before place %d differ but are not reported: A %d..%d, B %d..%d", i+1, posA+1, ha.Start, posB+1, hb.Start)
		}
		posA, posB = ha.End, hb.End
	}
	if !exEqualLines(exLines(p.docA, posA, p.docA.Lines.Len()), exLines(p.docB, posB, p.docB.Lines.Len())) {
		exFailf("P4", "lines after the last place differ but are not reported: A from %d, B from %d", posA+1, posB+1)
	}
}

type exTotals struct {
	pairs, runs, maxStep int
}

type exFile struct {
	lines []string
	raw   []byte
}

func exLF(lines []string) exFile { return exFile{lines, exJoin(lines)} }

func exReadsAs(doc *text.Document, want []string) bool {
	if doc.Lines.Len() != len(want) {
		return false
	}
	for i, l := range exLines(doc, 0, doc.Lines.Len()) {
		if string(l) != want[i] {
			return false
		}
	}
	return true
}

func exCheckPair(t *testing.T, seen map[exSeenKey]string, tot *exTotals, fileA, fileB exFile) {
	t.Helper()
	rawA, rawB := fileA.raw, fileB.raw
	docA, docB := text.Load(rawA), text.Load(rawB)
	for _, f := range []struct {
		file *exFile
		doc  *text.Document
	}{{&fileA, docA}, {&fileB, docB}} {
		if !exReadsAs(f.doc, f.file.lines) {
			t.Fatalf("\nP3 VIOLATED: a file is read as different lines than it holds\nfile: %q\nholds: %q\nread as: %q\n", f.file.raw, f.file.lines, exLines(f.doc, 0, f.doc.Lines.Len()))
		}
	}
	p := &exPair{rawA: rawA, rawB: rawB, docA: docA, docB: docB, a: session.New(docA), b: session.New(docB), seen: seen}
	defer func() {
		r := recover()
		if r == nil {
			tot.pairs++
			tot.runs += p.runs
			tot.maxStep = max(tot.maxStep, p.maxStep)
			return
		}
		property, detail := "P7", fmt.Sprintf("the code panicked: %v", r)
		if v, ok := r.(exViolation); ok {
			property, detail = v.property, v.detail
		}
		t.Fatalf("\n%s VIOLATED: %s\nfile A: %q\nfile B: %q\nwhat the two people did:\n  %s\n",
			property, detail, rawA, rawB, strings.Join(p.trail, "\n  "))
	}()
	p.explore(0, 0)
}

func exEnv(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return v
	}
	return def
}

func exJoin(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// exAllFiles returns every sequence of at most maxLen lines over alphabet.
func exAllFiles(alphabet []string, maxLen int) [][]string {
	files := [][]string{nil}
	level := [][]string{nil}
	for n := 1; n <= maxLen; n++ {
		var next [][]string
		for _, f := range level {
			for _, l := range alphabet {
				next = append(next, append(append([]string{}, f...), l))
			}
		}
		files = append(files, next...)
		level = next
	}
	return files
}

func exUnique(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	return lines
}

// Scope 1: every pair of files of up to GAPDIFF_PROVE_LEN lines where each
// line is "a" or "b", with every realign choice.
func TestExhaustiveSmallFiles(t *testing.T) {
	maxLen := exEnv("GAPDIFF_PROVE_LEN", 8)
	files := exAllFiles([]string{"a", "b"}, maxLen)
	seen, tot := map[exSeenKey]string{}, &exTotals{}
	for i, fa := range files {
		for _, fb := range files[i:] {
			exCheckPair(t, seen, tot, exLF(fa), exLF(fb))
		}
	}
	t.Logf("scope 1: lines from {a,b}, up to %d lines: %d file pairs, %d complete runs, longest run %d steps", maxLen, tot.pairs, tot.runs, tot.maxStep)
}

// Scope 2: every pair of byte encodings of files of up to 3 lines where each
// line is empty or "a": LF or CRLF, with or without a final newline, with or
// without a BOM.
func TestExhaustiveFormats(t *testing.T) {
	var raws []exFile
	for _, f := range exAllFiles([]string{"", "a"}, 3) {
		for _, eol := range []string{"\n", "\r\n"} {
			for _, final := range []bool{true, false} {
				for _, bom := range []bool{false, true} {
					// A last line that is empty only exists when a final
					// newline ends it, and an empty file has no newline.
					if len(f) == 0 && final || len(f) > 0 && !final && f[len(f)-1] == "" {
						continue
					}
					raw := strings.Join(f, eol)
					if final {
						raw += eol
					}
					if bom {
						raw = "\xef\xbb\xbf" + raw
					}
					raws = append(raws, exFile{f, []byte(raw)})
				}
			}
		}
	}
	seen, tot := map[exSeenKey]string{}, &exTotals{}
	for i, ra := range raws {
		for _, rb := range raws[i:] {
			exCheckPair(t, seen, tot, ra, rb)
		}
	}
	t.Logf("scope 2: %d byte encodings: %d file pairs, %d complete runs, longest run %d steps", len(raws), tot.pairs, tot.runs, tot.maxStep)
}

type exEdit struct {
	op  byte
	pos int
}

func exApply(lines []string, e exEdit, tag string) []string {
	out := append([]string{}, lines[:e.pos]...)
	switch e.op {
	case 'c':
		out = append(out, "changed "+tag)
		return append(out, lines[e.pos+1:]...)
	case 'i':
		out = append(out, "inserted "+tag)
		return append(out, lines[e.pos:]...)
	}
	return append(out, lines[e.pos+1:]...)
}

func exEdits(n int) []exEdit {
	var es []exEdit
	for pos := 0; pos <= n; pos++ {
		es = append(es, exEdit{'i', pos})
		if pos < n {
			es = append(es, exEdit{'c', pos}, exEdit{'d', pos})
		}
	}
	return es
}

// Scope 3: a file of n distinct lines against the same file with one line
// changed, inserted or deleted, for every n up to GAPDIFF_PROVE_ONE and every
// position, with every realign choice. This is where the doubling and
// halving search runs past its first probe.
func TestExhaustiveOneEdit(t *testing.T) {
	maxN := exEnv("GAPDIFF_PROVE_ONE", 100)
	seen, tot := map[exSeenKey]string{}, &exTotals{}
	for n := 0; n <= maxN; n++ {
		base := exUnique(n)
		for _, e := range exEdits(n) {
			exCheckPair(t, seen, tot, exLF(base), exLF(exApply(base, e, "x")))
		}
	}
	t.Logf("scope 3: one edit, up to %d lines: %d file pairs, %d complete runs, longest run %d steps", maxN, tot.pairs, tot.runs, tot.maxStep)
}

// Scope 4: the same with two edits, for every n up to GAPDIFF_PROVE_TWO and
// every pair of positions.
func TestExhaustiveTwoEdits(t *testing.T) {
	maxN := exEnv("GAPDIFF_PROVE_TWO", 18)
	seen, tot := map[exSeenKey]string{}, &exTotals{}
	for n := 1; n <= maxN; n++ {
		base := exUnique(n)
		for _, e1 := range exEdits(n) {
			once := exApply(base, e1, "x")
			for _, e2 := range exEdits(len(once)) {
				exCheckPair(t, seen, tot, exLF(base), exLF(exApply(once, e2, "y")))
			}
		}
	}
	t.Logf("scope 4: two edits, up to %d lines: %d file pairs, %d complete runs, longest run %d steps", maxN, tot.pairs, tot.runs, tot.maxStep)
}

func exSoloFiles() [][]byte {
	var raws [][]byte
	for _, f := range exAllFiles([]string{"a", "b"}, 3) {
		raws = append(raws, exJoin(f))
	}
	for _, n := range []int{9, 20, 70} {
		raws = append(raws, exJoin(exUnique(n)))
	}
	return raws
}

func exSolo(t *testing.T, raw []byte, keys string, body func(s *session.Session, doc *text.Document)) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			property, detail := "P7", fmt.Sprintf("the code panicked: %v", r)
			if v, ok := r.(exViolation); ok {
				property, detail = v.property, v.detail
			}
			t.Fatalf("\n%s VIOLATED: %s\nfile: %q\nkeys one person pressed: %s\n", property, detail, raw, keys)
		}
	}()
	doc := text.Load(raw)
	body(session.New(doc), doc)
}

func exPress(s *session.Session, key byte) {
	switch key {
	case 's':
		s.Answer(session.Same)
	case 'd':
		s.Answer(session.Different)
	case 'u':
		s.Undo()
	case 'j':
		s.Move(1)
	case 'k':
		s.Move(-1)
	case 'G':
		s.Move(1 << 30)
	}
}

// Scope 5: one person, any keys. Every key sequence of up to
// GAPDIFF_PROVE_KEYS keys, alone and after the six presses of d that reach a
// realign round, must leave a screen that covers a valid line range.
func TestExhaustiveAnyKeys(t *testing.T) {
	maxKeys := exEnv("GAPDIFF_PROVE_KEYS", 7)
	const alphabet = "sdujkG"
	sequences := 0
	for _, raw := range exSoloFiles() {
		for _, prefix := range []string{"", "dddddd"} {
			for n := range maxKeys + 1 {
				seq := make([]byte, n)
				var walk func(i int)
				walk = func(i int) {
					if i < n {
						for k := range len(alphabet) {
							seq[i] = alphabet[k]
							walk(i + 1)
						}
						return
					}
					sequences++
					keys := prefix + string(seq)
					exSolo(t, raw, keys, func(s *session.Session, doc *text.Document) {
						for k := range len(keys) {
							exPress(s, keys[k])
						}
						pr := s.Prompt()
						if pr.Step < 1 || pr.From < 0 || pr.From > pr.To || pr.To > doc.Lines.Len() {
							exFailf("P7", "screen at step %d covers lines %d to %d of a %d-line file", pr.Step, pr.From, pr.To, doc.Lines.Len())
						}
					})
				}
				walk(0)
			}
		}
	}
	t.Logf("scope 5: %d key sequences of up to %d keys on %d files", sequences, maxKeys, len(exSoloFiles()))
}

// Scope 6: whatever two people answer, a search ends. Every sequence of 16
// answers after the first two presses of d must have left the search rounds.
func TestExhaustiveSearchEnds(t *testing.T) {
	const answers = 16
	for _, raw := range exSoloFiles() {
		for bits := range 1 << answers {
			keys := []byte("dd")
			for i := range answers {
				keys = append(keys, "sd"[bits>>i&1])
			}
			exSolo(t, raw, string(keys), func(s *session.Session, _ *text.Document) {
				for _, k := range keys {
					if k := s.Prompt().Kind; k == session.Realign || k == session.Done {
						return
					}
					exPress(s, k)
				}
				if s.Prompt().Kind == session.Search {
					exFailf("P2", "still searching after %d answers", answers)
				}
			})
		}
	}
	t.Logf("scope 6: %d answer sequences on %d files", 1<<answers, len(exSoloFiles()))
}
