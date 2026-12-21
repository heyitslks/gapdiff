// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package session_test

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// endOfFileLine is the line that checkResult once used to stand for the
// end of a file.
const endOfFileLine = "\x00end of file"

// Property, guarding a265ccd (#9), where checkResult took a file line
// "\x00end of file" for the end of the other file and failed a correct
// result: for any two files whose lines include that line, the result both
// sides reach passes checkResult.
func TestPropertyAResultWithTheEndOfFileLinePassesTheCheck(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 0xa265ccd)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	pool := []string{endOfFileLine, endOfFileLine, "", "a", endOfFileLine + "\r", "line"}
	line := func() string { return pool[rng.IntN(len(pool))] }
	for c := range 400 {
		a := make([]string, rng.IntN(12))
		for i := range a {
			a[i] = line()
		}
		b := slices.Clone(a)
		for range 1 + rng.IntN(3) {
			at := rng.IntN(len(b) + 1)
			switch rng.IntN(3) {
			case 0:
				b = slices.Insert(b, at, line())
			case 1:
				b = b[:at]
			case 2:
				b = append(b, endOfFileLine)
			}
		}
		if rng.IntN(2) == 0 {
			a, b = b, a
		}
		fa, fb := file(a), file(b)
		t.Run(strconv.Itoa(c), func(t *testing.T) { checkResult(t, fa, fb, simulate(t, fa, fb)) })
		if t.Failed() {
			t.Fatalf("case %d failed:\nA %q\nB %q", c, fa, fb)
		}
	}
}

// pastAction is one thing a person can do to a session.
type pastAction struct {
	name string
	do   func(*session.Session)
}

func randomPastAction(rng *rand.Rand) pastAction {
	switch r := rng.IntN(20); {
	case r < 7:
		return pastAction{"s", func(s *session.Session) { s.Answer(session.Same) }}
	case r < 14:
		return pastAction{"d", func(s *session.Session) { s.Answer(session.Different) }}
	case r < 17:
		delta := rng.IntN(9) - 4
		return pastAction{fmt.Sprintf("move %d", delta), func(s *session.Session) { s.Move(delta) }}
	default:
		return pastAction{"u", func(s *session.Session) { s.Undo() }}
	}
}

// Property, guarding 3402845 (#21), which keeps the prompt of a step until
// the step changes, and bf88283 (#23), which hashes a search step on from
// the earlier steps of the same anchor: after any sequence of verdicts,
// moves and undos, the prompt a session shows equals the prompt of a new
// session given the same sequence, and a search step shows
// fingerprint.Prefix of the lines it covers.
func TestPropertyThePromptIsTheSameAsAfterAFreshReplay(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 0xbf88283)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	searches := 0
	for c := range 300 {
		raw, _ := randomPair(rng)
		doc := text.Load([]byte(raw))
		played := make([]pastAction, 30)
		for i := range played {
			played[i] = randomPastAction(rng)
		}
		s := session.New(doc)
		for i, a := range played {
			s.Prompt()
			a.do(s)
			got := s.Prompt()

			fresh := session.New(doc)
			for _, b := range played[:i+1] {
				b.do(fresh)
			}
			if want := fresh.Prompt(); !reflect.DeepEqual(got, want) {
				t.Fatalf("case %d, %d lines, after %v: shows %+v, a fresh replay shows %+v",
					c, doc.Lines.Len(), pastActionNames(played[:i+1]), got, want)
			}
			if got.Kind == session.Search {
				searches++
				if want := fingerprint.Prefix(doc.Lines.Range(got.From, got.To), got.Cut); got.Fingerprint != want {
					t.Fatalf("case %d, %d lines, after %v: search of lines %d to %d shows %v, want %v",
						c, doc.Lines.Len(), pastActionNames(played[:i+1]), got.From, got.To, got.Fingerprint, want)
				}
			}
		}
	}
	t.Logf("%d search steps checked", searches)
}

func pastActionNames(as []pastAction) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.name
	}
	return out
}
