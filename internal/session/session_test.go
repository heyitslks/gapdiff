// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package session_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

type hunks = []session.Hunk

func numbered(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	return lines
}

func file(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func edit(lines []string, f func([]string) []string) []string {
	return f(slices.Clone(lines))
}

func TestOutcomes(t *testing.T) {
	base := numbered(20)
	modify := func(idx ...int) []string {
		return edit(base, func(l []string) []string {
			for _, i := range idx {
				l[i] = "changed"
			}
			return l
		})
	}
	tests := []struct {
		name         string
		a, b         string
		outcome      session.Outcome
		hunksA, hunk hunks
	}{
		{"identical", file(base), file(base), session.Identical, nil, nil},
		{"both empty", "", "", session.Identical, nil, nil},
		{"CRLF and LF", file(base), strings.ReplaceAll(file(base), "\n", "\r\n"), session.FormatOnly, nil, nil},
		{"BOM", file(base), "\xEF\xBB\xBF" + file(base), session.FormatOnly, nil, nil},
		{"missing final newline", file(base), strings.TrimSuffix(file(base), "\n"), session.FormatOnly, nil, nil},
		{"one modified line", file(base), file(modify(9)), session.Differs, hunks{{9, 10}}, hunks{{9, 10}}},
		{"one inserted line", file(base), file(slices.Insert(slices.Clone(base), 9, "new")), session.Differs, hunks{{9, 9}}, hunks{{9, 10}}},
		{"one deleted line", file(base), file(slices.Delete(slices.Clone(base), 9, 10)), session.Differs, hunks{{9, 10}}, hunks{{9, 9}}},
		{"appended lines", file(base), file(append(slices.Clone(base), "x", "y", "z")), session.Differs, hunks{{20, 20}}, hunks{{20, 23}}},
		{"truncated file", file(base), file(base[:15]), session.Differs, hunks{{15, 20}}, hunks{{15, 15}}},
		{"empty and non-empty", "", file(base), session.Differs, hunks{{0, 0}}, hunks{{0, 20}}},
		{"edit at line 1", file(base), file(modify(0)), session.Differs, hunks{{0, 1}}, hunks{{0, 1}}},
		{"edit at the last line", file(base), file(modify(19)), session.Differs, hunks{{19, 20}}, hunks{{19, 20}}},
		{"edit at the second to last line", file(base), file(modify(18)), session.Differs, hunks{{18, 19}}, hunks{{18, 19}}},
		{"two edits", file(base), file(modify(3, 15)), session.Differs, hunks{{3, 4}, {15, 16}}, hunks{{3, 4}, {15, 16}}},
		{"three edits", file(base), file(modify(2, 9, 17)), session.Differs, hunks{{2, 3}, {9, 10}, {17, 18}}, hunks{{2, 3}, {9, 10}, {17, 18}}},
		{"edits two lines apart merge", file(base), file(modify(9, 11)), session.Differs, hunks{{9, 12}}, hunks{{9, 12}}},
		{"adjacent edits merge", file(base), file(modify(9, 10)), session.Differs, hunks{{9, 11}}, hunks{{9, 11}}},
		{"edits three lines apart stay separate", file(base), file(modify(9, 13)), session.Differs, hunks{{9, 10}, {13, 14}}, hunks{{9, 10}, {13, 14}}},
		{"trailing space", file(base), file(edit(base, func(l []string) []string { l[4] += " "; return l })), session.Differs, hunks{{4, 5}}, hunks{{4, 5}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := simulate(t, tt.a, tt.b)
			if r.a.Outcome != tt.outcome || r.b.Outcome != tt.outcome {
				t.Errorf("outcomes = %v, %v, want %v", r.a.Outcome, r.b.Outcome, tt.outcome)
			}
			if !reflect.DeepEqual(r.a.Hunks, tt.hunksA) {
				t.Errorf("A hunks = %v, want %v", r.a.Hunks, tt.hunksA)
			}
			if !reflect.DeepEqual(r.b.Hunks, tt.hunk) {
				t.Errorf("B hunks = %v, want %v", r.b.Hunks, tt.hunk)
			}
		})
	}
}

func TestIdenticalFilesTakeOneRound(t *testing.T) {
	r := simulate(t, file(numbered(500)), file(numbered(500)))
	if r.a.Step != 2 {
		t.Errorf("done at step %d, want 2", r.a.Step)
	}
}

func TestOneEditInALargeFileTakesLogarithmicSteps(t *testing.T) {
	base := numbered(10_000)
	r := simulate(t, file(base), file(edit(base, func(l []string) []string { l[5000] = "changed"; return l })))
	if !reflect.DeepEqual(r.a.Hunks, hunks{{5000, 5001}}) {
		t.Fatalf("hunks = %v, want [{5000 5001}]", r.a.Hunks)
	}
	if limit := 2*14 + 6; r.a.Step > limit {
		t.Errorf("done at step %d, want at most %d for 10000 lines", r.a.Step, limit)
	}
}

func TestUndoReturnsToThePreviousPrompt(t *testing.T) {
	base := numbered(60)
	b := edit(base, func(l []string) []string {
		l[5] = "changed"
		l = slices.Insert(l, 30, "new 1", "new 2")
		return slices.Delete(l, 50, 52)
	})
	r := simulate(t, file(base), file(b))
	if len(r.a.Hunks) != 3 {
		t.Fatalf("got hunks %v, want 3", r.a.Hunks)
	}
	for i, want := range slices.Backward(r.promptsBeforeA) {
		r.sa.Undo()
		if got := r.sa.Prompt(); !reflect.DeepEqual(got, want) {
			t.Fatalf("after undo to step %d:\n got %+v\nwant %+v", i+1, got, want)
		}
	}
	r.sa.Undo()
	if got := r.sa.Prompt(); !reflect.DeepEqual(got, r.promptsBeforeA[0]) {
		t.Fatalf("undo at step 1 changed the prompt to %+v", got)
	}
}

func TestInputsTheRoundIgnores(t *testing.T) {
	s := session.New(text.Load([]byte(file(numbered(10)))))
	before := s.Prompt()
	s.Move(3)
	if got := s.Prompt(); !reflect.DeepEqual(got, before) {
		t.Errorf("Move outside Realign changed the prompt to %+v", got)
	}

	s.Answer(session.Different)
	s.Answer(session.Different)
	s.Answer(session.Different)
	for s.Prompt().Kind == session.Search {
		s.Answer(session.Different)
	}
	realign := s.Prompt()
	if realign.Kind != session.Realign || realign.Start != 0 {
		t.Fatalf("got %+v, want Realign at line 0", realign)
	}
	s.Answer(session.Different)
	stepped := realign
	stepped.Step++
	if got := s.Prompt(); !reflect.DeepEqual(got, stepped) {
		t.Errorf("d in Realign gave %+v, want the same round one step on", got)
	}
	s.Undo()
	if got := s.Prompt(); !reflect.DeepEqual(got, realign) {
		t.Errorf("u after d in Realign gave %+v, want %+v", got, realign)
	}

	s.Move(-5)
	if got := s.Prompt().From; got != 0 {
		t.Errorf("cursor = %d after moving above the start, want 0", got)
	}
	s.Move(100)
	if got := s.Prompt().From; got != 10 {
		t.Errorf("cursor = %d after moving past the end, want 10", got)
	}

	s.Answer(session.Same)
	done := s.Prompt()
	if done.Kind != session.Done {
		t.Fatalf("got %+v, want Done", done)
	}
	s.Answer(session.Same)
	s.Answer(session.Different)
	if got := s.Prompt(); !reflect.DeepEqual(got, done) {
		t.Errorf("a verdict in Done changed the prompt to %+v", got)
	}
}

func TestSearchThatReachesTheEndOnBothSidesFinishes(t *testing.T) {
	doc := text.Load([]byte(file(numbered(5))))
	a, b := session.New(doc), session.New(doc)
	for _, s := range []*session.Session{a, b} {
		s.Answer(session.Different)
		s.Answer(session.Different)
	}
	for range 3 {
		pa, pb := a.Prompt(), b.Prompt()
		if pa.Kind == session.Done {
			break
		}
		if pa.Fingerprint != pb.Fingerprint {
			t.Fatalf("identical files show different fingerprints at %+v", pa)
		}
		a.Answer(session.Same)
		b.Answer(session.Same)
	}
	if got := a.Prompt(); got.Kind != session.Done || got.Outcome != session.FormatOnly {
		t.Errorf("after a mistaken d on identical text, got %+v, want Done with FormatOnly", got)
	}
}

// A mistaken d on a range past the end of both files narrows the search to a
// range that still runs past the end, and s there finishes it.
func TestBisectThatReachesTheEndOnBothSidesFinishes(t *testing.T) {
	doc := text.Load([]byte(file(numbered(10))))
	a, b := session.New(doc), session.New(doc)
	for _, v := range []session.Verdict{session.Different, session.Different, session.Same, session.Different} {
		a.Answer(v)
		b.Answer(v)
	}
	if pa, pb := a.Prompt(), b.Prompt(); pa.Kind != session.Search || !pa.Cut || pa.Fingerprint != pb.Fingerprint {
		t.Fatalf("got %+v and %+v, want the same search past the end of the file on both sides", pa, pb)
	}
	a.Answer(session.Same)
	if got := a.Prompt(); got.Kind != session.Done || got.Outcome != session.FormatOnly {
		t.Errorf("after a mistaken d on identical text, got %+v, want Done with FormatOnly", got)
	}
}

func TestRandomEdits(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	steps, most := 0, 0
	const cases = 2000
	for c := range cases {
		a, b := randomPair(rng)
		t.Run(strconv.Itoa(c), func(t *testing.T) {
			r := simulate(t, a, b)
			checkResult(t, a, b, r)
			steps += r.a.Step
			most = max(most, r.a.Step)
		})
		if t.Failed() {
			t.Fatalf("case %d failed:\nA %q\nB %q", c, a, b)
		}
	}
	t.Logf("%d cases, %.1f steps on average, %d at most", cases, float64(steps)/cases, most)
}

func loadLines(raw string) [][]byte {
	ls := text.Load([]byte(raw)).Lines
	return slices.Collect(ls.Range(0, ls.Len()))
}

func checkResult(t *testing.T, a, b string, r run) {
	t.Helper()
	la, lb := loadLines(a), loadLines(b)
	want := session.Differs
	switch {
	case a == b:
		want = session.Identical
	case slices.EqualFunc(la, lb, bytes.Equal):
		want = session.FormatOnly
	}
	if r.a.Outcome != want || r.b.Outcome != want {
		t.Fatalf("outcomes %v and %v, want %v", r.a.Outcome, r.b.Outcome, want)
	}
	ha, hb := r.a.Hunks, r.b.Hunks
	if len(ha) != len(hb) {
		t.Fatalf("A has %d hunks, B has %d", len(ha), len(hb))
	}
	if (want == session.Differs) != (len(ha) > 0) {
		t.Fatalf("outcome %v with hunks %v", want, ha)
	}
	checkHunks(t, ha, len(la))
	checkHunks(t, hb, len(lb))
	for i := range ha {
		lineA, inA := lineAt(la, ha[i].Start)
		lineB, inB := lineAt(lb, hb[i].Start)
		if inA == inB && bytes.Equal(lineA, lineB) {
			t.Fatalf("hunk %d starts at A %d and B %d, where the files agree", i, ha[i].Start, hb[i].Start)
		}
	}
	if oa, ob := outside(la, ha), outside(lb, hb); !slices.EqualFunc(oa, ob, bytes.Equal) {
		t.Fatalf("lines outside the hunks differ:\nA %q\nB %q\nhunks A %v B %v", oa, ob, ha, hb)
	}
}

func checkHunks(t *testing.T, hs hunks, n int) {
	t.Helper()
	end := 0
	for _, h := range hs {
		if h.Start < end || h.End < h.Start || h.End > n {
			t.Fatalf("hunks %v are out of order or out of range for %d lines", hs, n)
		}
		end = h.End
	}
}

func lineAt(lines [][]byte, i int) ([]byte, bool) {
	if i >= len(lines) {
		return nil, false
	}
	return lines[i], true
}

func outside(lines [][]byte, hs hunks) [][]byte {
	var out [][]byte
	next := 0
	for _, h := range hs {
		out = append(out, lines[next:h.Start]...)
		next = h.End
	}
	return append(out, lines[next:]...)
}

func randomPair(rng *rand.Rand) (string, string) {
	pool := []string{"", "a", "b", "{", "}", "a "}
	line := func() string {
		if rng.IntN(2) == 0 {
			return pool[rng.IntN(len(pool))]
		}
		return fmt.Sprintf("line %d", rng.IntN(1000))
	}
	some := func() []string {
		l := make([]string, 1+rng.IntN(4))
		for i := range l {
			l[i] = line()
		}
		return l
	}

	a := make([]string, rng.IntN(60))
	for i := range a {
		a[i] = line()
	}
	b := slices.Clone(a)
	for range rng.IntN(6) {
		at := rng.IntN(len(b) + 1)
		switch rng.IntN(5) {
		case 0:
			b = slices.Insert(b, at, some()...)
		case 1:
			b = slices.Delete(b, at, min(len(b), at+1+rng.IntN(4)))
		case 2:
			if at < len(b) {
				b[at] = line()
			}
		case 3:
			b = append(b, some()...)
		case 4:
			b = b[:at]
		}
	}
	if rng.IntN(2) == 0 {
		a, b = b, a
	}
	return render(rng, a), render(rng, b)
}

func render(rng *rand.Rand, lines []string) string {
	var sb strings.Builder
	if rng.IntN(8) == 0 {
		sb.WriteString("\xEF\xBB\xBF")
	}
	crlf := rng.IntN(4)
	for i, l := range lines {
		sb.WriteString(l)
		if i == len(lines)-1 && rng.IntN(6) == 0 {
			break
		}
		if crlf == 0 || (crlf == 1 && rng.IntN(2) == 0) {
			sb.WriteString("\r\n")
		} else {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

// The fingerprint of a step can cover the whole file. The screen asks for
// the prompt after every key, so asking again must not work it out again.
func TestAskingForTheSamePromptAgainDoesNoWork(t *testing.T) {
	s := session.New(text.Load([]byte(file(numbered(1000)))))
	check := func(step string) {
		t.Helper()
		first := s.Prompt()
		if got := testing.AllocsPerRun(10, func() { s.Prompt() }); got != 0 {
			t.Errorf("%s: asking again allocates %v times", step, got)
		}
		if again := s.Prompt(); !reflect.DeepEqual(again, first) {
			t.Errorf("%s: asking again gave %+v, first %+v", step, again, first)
		}
	}
	check("bytes")
	s.Answer(session.Different)
	check("rest")
	s.Answer(session.Different)
	check("search")
	for s.Prompt().Kind != session.Realign {
		s.Answer(session.Different)
	}
	check("realign")
	s.Move(1)
	check("realign after a move")
	s.Undo()
	check("after undo")
}

// A search step hashes on from what earlier steps hashed. Whatever came
// before, after undo too and after a realign moved the anchor, it must show
// what fingerprint.Prefix gives its lines.
func TestEverySearchStepShowsThePrefixFingerprint(t *testing.T) {
	// About 6 MiB.
	base := make([]string, 20_000)
	for i := range base {
		base[i] = strconv.Itoa(i) + strings.Repeat(" of a file that runs to many MiB", 9)
	}
	changed := edit(base, func(l []string) []string {
		l[10_000] = "changed"
		l[19_000] = "changed"
		return l
	})
	docA, docB := text.Load([]byte(file(base))), text.Load([]byte(file(changed)))
	a, b := session.New(docA), session.New(docB)
	searches := 0
	check := func(when string) {
		t.Helper()
		for _, side := range []struct {
			s   *session.Session
			doc *text.Document
		}{{a, docA}, {b, docB}} {
			p := side.s.Prompt()
			if p.Kind != session.Search {
				continue
			}
			searches++
			if want := fingerprint.Prefix(side.doc.Lines.Range(p.From, p.To), p.Cut); p.Fingerprint != want {
				t.Fatalf("%s, step %d, lines %d to %d: shows %v, want %v", when, p.Step, p.From, p.To, p.Fingerprint, want)
			}
		}
	}
	play := func(when string) {
		t.Helper()
		for a.Prompt().Kind != session.Done {
			check(when)
			if a.Prompt().Kind == session.Realign {
				// One line changed, so the windows match one line on.
				a.Move(1)
				b.Move(1)
			}
			v := session.Different
			if a.Prompt().Fingerprint == b.Prompt().Fingerprint {
				v = session.Same
			}
			a.Answer(v)
			b.Answer(v)
		}
		if got, want := a.Prompt().Hunks, (hunks{{10_000, 10_001}, {19_000, 19_001}}); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: hunks %v, want %v", when, got, want)
		}
	}

	play("first run")
	for a.Prompt().Step > 1 {
		a.Undo()
		b.Undo()
		check("undo")
	}
	play("run after undo to the start")
	if searches < 100 {
		t.Errorf("checked %d search screens, want at least 100", searches)
	}
}

// A prompt that is remembered must still follow every change of the step.
func TestThePromptFollowsEveryChangeOfTheStep(t *testing.T) {
	doc := text.Load([]byte(file(numbered(50))))
	lines := doc.Lines
	s := session.New(doc)
	want := func(what string, got, want fingerprint.Fingerprint) {
		t.Helper()
		if got != want {
			t.Errorf("%s shows %v, want %v", what, got, want)
		}
	}
	want("step 1", s.Prompt().Fingerprint, fingerprint.Bytes(doc.Raw))
	s.Answer(session.Different)
	want("the rest", s.Prompt().Fingerprint, fingerprint.Rest(lines.Range(0, lines.Len())))
	s.Answer(session.Different)
	want("the first 8 lines", s.Prompt().Fingerprint, fingerprint.Prefix(lines.Range(0, 8), false))
	s.Undo()
	want("the rest after undo", s.Prompt().Fingerprint, fingerprint.Rest(lines.Range(0, lines.Len())))
	s.Undo()
	want("step 1 after undo", s.Prompt().Fingerprint, fingerprint.Bytes(doc.Raw))
	for s.Prompt().Kind != session.Realign {
		s.Answer(session.Different)
	}
	want("the realign window", s.Prompt().Fingerprint, fingerprint.Window(lines.Range(0, 3), false))
	s.Move(2)
	want("the window after a move", s.Prompt().Fingerprint, fingerprint.Window(lines.Range(2, 5), false))
	s.Move(100)
	want("the window at the end", s.Prompt().Fingerprint, fingerprint.Window(lines.Range(0, 0), true))
	s.Answer(session.Different)
	want("the window after a key realign ignores", s.Prompt().Fingerprint, fingerprint.Window(lines.Range(0, 0), true))
}

func TestFindGoesToTheFirstPlaceThatShowsTheWords(t *testing.T) {
	// The three lines at line 9 are also at line 4 and line 14.
	doc := text.Load([]byte(strings.Repeat("x\ny\nz\na\nb\n", 4)))
	n := doc.Lines.Len()
	s := session.New(doc)
	shown := func(from, to int, cut bool) [3]string {
		return fingerprint.Window(doc.Lines.Range(from, to), cut).Words
	}
	if s.Find(shown(3, 6, false)) || s.Prompt().Kind != session.Bytes {
		t.Error("Find before a realign round found something")
	}
	for s.Prompt().Kind != session.Realign {
		s.Answer(session.Different)
	}
	step := s.Prompt().Step
	for _, tt := range []struct {
		name  string
		words [3]string
		at    int
	}{
		{"the first of four", shown(8, 11, false), 3},
		{"the first differing line, behind the cursor", shown(0, 3, false), 0},
		{"the last line", shown(n-1, n, true), n - 1},
		{"the end of the file", shown(n, n, true), n},
	} {
		if !s.Find(tt.words) || s.Prompt().From != tt.at {
			t.Errorf("%s: cursor at index %d, want %d", tt.name, s.Prompt().From, tt.at)
		}
	}
	s.Move(-2)
	if s.Find([3]string{"zoo", "zoo", "zoo"}) || s.Prompt().From != n-2 {
		t.Errorf("words that no place shows: cursor at index %d, want it left at %d", s.Prompt().From, n-2)
	}
	if s.Prompt().Step != step {
		t.Errorf("Find changed the step to %d", s.Prompt().Step)
	}
}
