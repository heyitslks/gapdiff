// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package session_test

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

func randomLines(r *rand.Rand) string {
	var b strings.Builder
	for range r.IntN(40) {
		b.WriteString([]string{"a", "b", "c", ""}[r.IntN(4)])
		b.WriteString("\n")
	}
	return b.String()
}

// Until the result is shown, s and d each count as exactly one step in
// every kind of round, and u after either gives back the prompt from before
// it. Before the fix, d in a realign round was not a step.
func TestPropertyEveryAnswerIsOneStepThatUndoTakesBack(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	for range 2_000 {
		s := session.New(text.Load([]byte(randomLines(r))))
		for range 60 {
			before := s.Prompt()
			switch r.IntN(5) {
			case 0:
				s.Move(r.IntN(9) - 4)
				if got := s.Prompt(); got.Step != before.Step || got.Kind != before.Kind {
					t.Fatalf("a move went from %+v to %+v", before, got)
				}
				continue
			case 1:
				s.Undo()
				continue
			}
			v := session.Same
			if r.IntN(2) == 0 {
				v = session.Different
			}
			s.Answer(v)
			after := s.Prompt()
			if before.Kind == session.Done {
				if !reflect.DeepEqual(after, before) {
					t.Fatalf("an answer after the result changed %+v to %+v", before, after)
				}
				continue
			}
			if after.Step != before.Step+1 {
				t.Fatalf("verdict %d in round kind %d went from step %d to step %d", v, before.Kind, before.Step, after.Step)
			}
			s.Undo()
			if got := s.Prompt(); !reflect.DeepEqual(got, before) {
				t.Fatalf("u after verdict %d gave %+v, want %+v", v, got, before)
			}
			s.Answer(v)
		}
	}
}

// When two people in step press different keys by mistake, both screens
// show the same step number afterwards, and one u on each side puts both
// back where they were. This is what the README tells people to do.
func TestPropertyOneUndoEachRepairsOneWrongKey(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	for range 2_000 {
		fileA := randomLines(r)
		fileB := fileA
		if r.IntN(4) > 0 {
			fileB = randomLines(r)
		}
		a, b := session.New(text.Load([]byte(fileA))), session.New(text.Load([]byte(fileB)))
		stop := r.IntN(30)
		for step := 0; ; step++ {
			pa, pb := a.Prompt(), b.Prompt()
			if pa.Kind == session.Done {
				break
			}
			if pa.Kind == session.Realign {
				i, j := closestMatch(windows(a), windows(b))
				moveTo(a, i)
				moveTo(b, j)
				pa, pb = a.Prompt(), b.Prompt()
			}
			honest := session.Different
			if pa.Fingerprint == pb.Fingerprint {
				honest = session.Same
			}
			if step == stop {
				a.Answer(session.Same)
				b.Answer(session.Different)
				if a.Prompt().Step != b.Prompt().Step {
					t.Fatalf("%q against %q: after s on one side and d on the other at step %d in round kind %d, the steps are %d and %d",
						fileA, fileB, pa.Step, pa.Kind, a.Prompt().Step, b.Prompt().Step)
				}
				a.Undo()
				b.Undo()
				if !reflect.DeepEqual(a.Prompt(), pa) || !reflect.DeepEqual(b.Prompt(), pb) {
					t.Fatalf("%q against %q: u on both sides did not restore step %d", fileA, fileB, pa.Step)
				}
			}
			a.Answer(honest)
			b.Answer(honest)
		}
	}
}
