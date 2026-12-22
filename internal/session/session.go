// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package session holds one side of a comparison: the round it is in, the
// places found so far, and the steps that undo goes back through.
package session

import (
	"iter"
	"slices"

	"github.com/heyitslks/gapdiff/internal/fingerprint"
	"github.com/heyitslks/gapdiff/internal/text"
)

// Verdict is what both people answer at one step.
type Verdict int

// Same says the two screens show the same colour and words, Different says
// they do not.
const (
	Same Verdict = iota + 1
	Different
)

// Kind is the kind of round a prompt belongs to.
type Kind int

// Bytes compares the whole file byte for byte, Rest every line from a point
// on, Search a range of lines, and Realign the lines at the cursor. Done
// shows the result.
const (
	Bytes Kind = iota
	Rest
	Search
	Realign
	Done
)

// Outcome is the result of a finished comparison.
type Outcome int

// Identical means the bytes match, FormatOnly that the lines match and the
// bytes do not, and Differs that some lines differ.
const (
	Identical Outcome = iota + 1
	FormatOnly
	Differs
)

// Hunk is a half-open range of this side's line indexes that differs from the
// other side. An empty hunk means the other side has extra lines at Start.
type Hunk struct {
	Start, End int
}

const (
	firstGallop = 8
	windowLines = 3
)

type round interface{ isRound() }

type bytesRound struct{}

type restRound struct{ anchor int }

type gallopRound struct{ anchor, lo int }

type bisectRound struct{ anchor, lo, hi int }

type realignRound struct{ start, cursor int }

type doneRound struct{ outcome Outcome }

func (bytesRound) isRound()   {}
func (restRound) isRound()    {}
func (gallopRound) isRound()  {}
func (bisectRound) isRound()  {}
func (realignRound) isRound() {}
func (doneRound) isRound()    {}

func (r gallopRound) k() int { return max(firstGallop, 2*r.lo) }

func (r bisectRound) k() int { return (r.lo + r.hi) / 2 }

type snapshot struct {
	round round
	hunks []Hunk
}

// Session is one side of a comparison. Its state is a function of its own
// document and the verdicts it has been given.
type Session struct {
	doc     *text.Document
	now     snapshot
	history []snapshot
	// prompt is the prompt of now, or nil until someone asks for it. Its
	// fingerprint can cover the whole file, so it is worked out once.
	prompt *Prompt
	// prefixes fingerprints the search prefixes after prefixesAnchor, for
	// every search step from that anchor. It is derived from doc alone, so
	// undo leaves it be.
	prefixes       *fingerprint.Prefixes
	prefixesAnchor int
}

// New starts a comparison of doc at its first step, the bytes round.
func New(doc *text.Document) *Session {
	return &Session{doc: doc, now: snapshot{round: bytesRound{}}}
}

// Prompt is what one screen shows for the current step.
type Prompt struct {
	Kind        Kind
	Step        int
	Fingerprint fingerprint.Fingerprint
	// From and To are the half-open line range the fingerprint covers. In
	// Realign, From is the cursor.
	From, To int
	// Cut says the file ended before the range the round asks about.
	Cut bool
	// Start is the first differing line while realigning.
	Start   int
	Outcome Outcome
	Hunks   []Hunk
}

// Prompt is what the screen shows at the current step.
func (s *Session) Prompt() Prompt {
	if s.prompt == nil {
		p := s.promptNow()
		s.prompt = &p
	}
	return *s.prompt
}

func (s *Session) promptNow() Prompt {
	p := Prompt{Step: len(s.history) + 1, Hunks: s.now.hunks}
	lines := s.doc.Lines
	switch r := s.now.round.(type) {
	case bytesRound:
		p.Kind, p.To = Bytes, lines.Len()
		p.Fingerprint = fingerprint.Bytes(s.doc.Raw)
	case restRound:
		p.Kind, p.From, p.To = Rest, r.anchor, lines.Len()
		p.Fingerprint = fingerprint.Rest(lines.Range(r.anchor, lines.Len()))
	case gallopRound:
		p.Kind = Search
		p.From, p.To, p.Cut = s.span(r.anchor, r.k())
		p.Fingerprint = s.prefixesAfter(r.anchor).Of(p.To-p.From, p.Cut)
	case bisectRound:
		p.Kind = Search
		p.From, p.To, p.Cut = s.span(r.anchor, r.k())
		p.Fingerprint = s.prefixesAfter(r.anchor).Of(p.To-p.From, p.Cut)
	case realignRound:
		p.Kind, p.Start = Realign, r.start
		p.From, p.To, p.Cut = s.span(r.cursor, windowLines)
		p.Fingerprint = fingerprint.Window(lines.Range(p.From, p.To), p.Cut)
	case doneRound:
		p.Kind, p.Outcome = Done, r.outcome
	}
	return p
}

func (s *Session) prefixesAfter(anchor int) *fingerprint.Prefixes {
	if s.prefixes == nil || s.prefixesAnchor != anchor {
		s.prefixes = fingerprint.NewPrefixes(func(from, to int) iter.Seq[[]byte] {
			return s.doc.Lines.Range(anchor+from, anchor+to)
		})
		s.prefixesAnchor = anchor
	}
	return s.prefixes
}

func (s *Session) span(from, k int) (int, int, bool) {
	n := s.doc.Lines.Len()
	return from, min(from+k, n), from+k > n
}

// Answer applies the verdict both people gave for the current step. Every
// verdict counts as a step until the result is shown. After that it does
// nothing.
func (s *Session) Answer(v Verdict) {
	next, ok := s.next(v)
	if !ok {
		return
	}
	s.history = append(s.history, s.now)
	s.enter(next)
}

// enter makes next the current step.
func (s *Session) enter(next snapshot) {
	s.now = next
	s.prompt = nil
}

func (s *Session) next(v Verdict) (snapshot, bool) {
	hunks := s.now.hunks
	at := func(r round) (snapshot, bool) { return snapshot{r, hunks}, true }
	restIdentical := func() (snapshot, bool) {
		if len(hunks) == 0 {
			return at(doneRound{FormatOnly})
		}
		return at(doneRound{Differs})
	}

	switch r := s.now.round.(type) {
	case bytesRound:
		if v == Same {
			return at(doneRound{Identical})
		}
		return at(restRound{anchor: 0})

	case restRound:
		if v == Same {
			return restIdentical()
		}
		return at(gallopRound{anchor: r.anchor})

	case gallopRound:
		k := r.k()
		if v == Same {
			if _, _, cut := s.span(r.anchor, k); cut {
				return restIdentical()
			}
			return at(gallopRound{r.anchor, k})
		}
		return at(narrow(r.anchor, r.lo, k))

	case bisectRound:
		k := r.k()
		if v == Same {
			if _, _, cut := s.span(r.anchor, k); cut {
				return restIdentical()
			}
			return at(narrow(r.anchor, k, r.hi))
		}
		return at(narrow(r.anchor, r.lo, k))

	case realignRound:
		if v != Same {
			// The round stays, and the key still counts as a step. Two
			// people who pressed different keys by mistake then show the
			// same step number, and one u on each side undoes both keys.
			return at(r)
		}
		hunks = append(slices.Clip(hunks), Hunk{r.start, r.cursor})
		if _, _, cut := s.span(r.cursor, windowLines); cut {
			return at(doneRound{Differs})
		}
		return at(restRound{anchor: r.cursor})
	}
	return snapshot{}, false
}

func narrow(anchor, same, different int) round {
	if different == same+1 {
		return realignRound{start: anchor + same, cursor: anchor + same}
	}
	return bisectRound{anchor, same, different}
}

// Move moves the realign cursor by delta lines, between the first differing
// line and the end of the file. Outside Realign it does nothing.
func (s *Session) Move(delta int) {
	r, ok := s.now.round.(realignRound)
	if !ok {
		return
	}
	r.cursor = min(max(r.cursor+delta, r.start), s.doc.Lines.Len())
	s.enter(snapshot{r, s.now.hunks})
}

// Find moves the realign cursor to the first place, from the first differing
// line on, that shows these three words, and says whether there is one. If
// there is none, or outside Realign, it does nothing.
func (s *Session) Find(words [3]string) bool {
	r, ok := s.now.round.(realignRound)
	if !ok {
		return false
	}
	// window holds the lines at cursor, read in one pass over the file.
	var window [][]byte
	cursor := r.start
	stopHere := func(cut bool) bool {
		if fingerprint.Window(slices.Values(window), cut).Words != words {
			return false
		}
		s.enter(snapshot{realignRound{r.start, cursor}, s.now.hunks})
		return true
	}
	n := s.doc.Lines.Len()
	for line := range s.doc.Lines.Range(r.start, n) {
		window = append(window, line)
		if len(window) < windowLines {
			continue
		}
		if stopHere(false) {
			return true
		}
		window = window[1:]
		cursor++
	}
	for ; cursor <= n; cursor++ {
		if stopHere(true) {
			return true
		}
		window = window[min(1, len(window)):]
	}
	return false
}

// Undo goes back one step. At the first step it does nothing.
func (s *Session) Undo() {
	if len(s.history) == 0 {
		return
	}
	s.enter(s.history[len(s.history)-1])
	s.history = s.history[:len(s.history)-1]
}
