package session_test

import (
	"testing"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

const maxSteps = 10_000

type run struct {
	a, b           session.Prompt
	sa             *session.Session
	promptsBeforeA []session.Prompt
}

func simulate(t testing.TB, fileA, fileB string) run {
	t.Helper()
	a := session.New(text.Load([]byte(fileA)))
	b := session.New(text.Load([]byte(fileB)))
	var r run
	for range maxSteps {
		pa, pb := a.Prompt(), b.Prompt()
		if pa.Kind != pb.Kind || pa.Step != pb.Step {
			t.Fatalf("out of step: A is %v at step %d, B is %v at step %d", pa.Kind, pa.Step, pb.Kind, pb.Step)
		}
		if pa.Kind == session.Done {
			r.a, r.b, r.sa = pa, pb, a
			return r
		}
		v := session.Different
		if pa.Kind == session.Realign {
			i, j := closestMatch(windows(a), windows(b))
			moveTo(a, i)
			moveTo(b, j)
			v = session.Same
		} else if pa.Fingerprint == pb.Fingerprint {
			v = session.Same
		}
		r.promptsBeforeA = append(r.promptsBeforeA, a.Prompt())
		a.Answer(v)
		b.Answer(v)
	}
	t.Fatalf("no result after %d steps", maxSteps)
	return r
}

func moveTo(s *session.Session, offset int) {
	s.Move(-maxSteps * maxSteps)
	s.Move(offset)
}

func windows(s *session.Session) []fingerprint.Fingerprint {
	moveTo(s, 0)
	var fps []fingerprint.Fingerprint
	for {
		p := s.Prompt()
		fps = append(fps, p.Fingerprint)
		s.Move(1)
		if s.Prompt().From == p.From {
			return fps
		}
	}
}

func closestMatch(a, b []fingerprint.Fingerprint) (int, int) {
	first := map[fingerprint.Fingerprint]int{}
	for j := len(b) - 1; j >= 0; j-- {
		first[b[j]] = j
	}
	bi, bj := -1, -1
	for i, fp := range a {
		if j, ok := first[fp]; ok && (bi < 0 || i+j < bi+bj) {
			bi, bj = i, j
		}
	}
	return bi, bj
}
