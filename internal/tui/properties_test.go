// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
)

// The smallest terminal that takes answers, as the README states it.
const minWidth, minHeight = 60, 12

func randomContent(r *rand.Rand) string {
	var b strings.Builder
	for range r.IntN(60) {
		b.WriteString([]string{"alpha", "beta", "", "gamma delta"}[r.IntN(4)])
		b.WriteString([]string{"\n", "\n", "\r\n"}[r.IntN(3)])
	}
	return b.String()
}

// On every terminal of at least 60 by 12, after any keys, the screen shows
// in full what two people compare: the step number, and until the result
// the colour's name and the three words. A "same lines, different format"
// result shows every format fact. Before the fix, a narrow terminal cut the
// words and the step number without a mark, a short one hid the fingerprint
// or some of the facts, and the colour was only a shade that terminals
// with fewer colours draw differently.
func TestPropertyTheScreenShowsEverythingPeopleCompare(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	keys := []string{"s", "d", "d", "d", "u", "j", "k", "G", "g", "n", "p"}
	for range 150 {
		content := randomContent(r)
		doc := text.Load([]byte(content))
		w, h := minWidth+r.IntN(140), minHeight+r.IntN(48)
		s := open(t, content, w, h)
		mirror := session.New(doc)
		for range 40 {
			switch k := keys[r.IntN(len(keys))]; k {
			case "s":
				mirror.Answer(session.Same)
				s.press(k)
			case "d":
				mirror.Answer(session.Different)
				s.press(k)
			case "u":
				mirror.Undo()
				s.press(k)
			default:
				mirror.Move(map[string]int{"j": 1, "k": -1, "G": doc.Lines.Len(), "g": -doc.Lines.Len(), "n": 1, "p": -1}[k])
				s.press(k)
			}
			p, screen := mirror.Prompt(), s.text()
			if want := fmt.Sprintf(" Step %d ", p.Step); !strings.Contains(screen, want) {
				t.Fatalf("%dx%d: no %q on:\n%s", w, h, want, screen)
			}
			if p.Kind != session.Done {
				label := p.Fingerprint.Colour.String() + " " + strings.Join(p.Fingerprint.Words[:], " ")
				if !strings.Contains(screen, strings.ToUpper(label)) && !strings.Contains(screen, spaced(label)) {
					t.Fatalf("%dx%d: no %q on:\n%s", w, h, label, screen)
				}
			}
			if p.Outcome == session.FormatOnly {
				for _, fact := range []string{"Line endings  ", "Final newline  ", "Byte order mark  ", "Size  ", "Lines  "} {
					if !strings.Contains(screen, fact) {
						t.Fatalf("%dx%d: no %q on:\n%s", w, h, fact, screen)
					}
				}
			}
		}
	}
}

// On a terminal smaller than 60 by 12, s and d do nothing, whatever the
// size and however often they are pressed. Before the fix they answered a
// fingerprint that was cut or not drawn at all.
func TestPropertyATerminalThatIsTooSmallTakesNoAnswer(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	for range 500 {
		w, h := 1+r.IntN(120), 1+r.IntN(40)
		if w >= minWidth && h >= minHeight {
			continue
		}
		s := open(t, "hello\n", w, h)
		before := s.raw()
		for range 1 + r.IntN(6) {
			s.press([]string{"s", "d"}[r.IntN(2)])
		}
		s.fits()
		if s.raw() != before || s.result() != "" {
			t.Fatalf("%dx%d: s and d changed the screen or gave the result %q", w, h, s.result())
		}
		if strings.Contains(strings.ReplaceAll(s.text(), " ", ""), "MIMIC") {
			t.Fatalf("%dx%d shows part of a fingerprint:\n%s", w, h, s.text())
		}
		s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		s.contains(" Step 1 ", "s same")
	}
}

func allLines(doc text.Document) [][]byte {
	return slices.Collect(doc.Lines.Range(0, doc.Lines.Len()))
}

// reformat writes the same lines with other line endings, another final
// newline and maybe a BOM.
func reformat(r *rand.Rand, lines [][]byte) []byte {
	var raw []byte
	if r.IntN(3) == 0 {
		raw = append(raw, 0xEF, 0xBB, 0xBF)
	}
	for i, l := range lines {
		raw = append(raw, l...)
		ends := []string{"\n", "\r\n"}
		if i == len(lines)-1 {
			ends = append(ends, "", "\r")
		}
		raw = append(raw, ends[r.IntN(len(ends))]...)
	}
	return raw
}

// Two files with the same lines and different bytes print different
// results after "same lines, different format", so the two people can see
// what differs. With at most three runs of CRLF lines a side, the two
// screens differ below the header too. Before the fix, "a\r\nb\n" and
// "a\nb\r\n" gave the same facts on both sides.
func TestPropertyAFormatOnlyResultSaysWhatDiffers(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	checked := 0
	for range 3_000 {
		var lines [][]byte
		for range 1 + r.IntN(6) {
			lines = append(lines, []byte([]string{"a", "b", ""}[r.IntN(3)]))
		}
		rawA, rawB := reformat(r, lines), reformat(r, lines)
		docA, docB := text.Load(rawA), text.Load(rawB)
		if bytes.Equal(rawA, rawB) || !slices.EqualFunc(allLines(docA), allLines(docB), bytes.Equal) {
			continue
		}
		checked++
		a := open(t, string(rawA), 80, 24).press("d", "s")
		b := open(t, string(rawB), 80, 24).press("d", "s")
		if !strings.Contains(a.result(), "same lines, different format") || a.result() == b.result() {
			t.Fatalf("%q and %q print the same result:\n%s", rawA, rawB, a.result())
		}
		_, belowA, _ := strings.Cut(a.text(), "\n")
		_, belowB, _ := strings.Cut(b.text(), "\n")
		if len(docA.CRLF) <= 3 && len(docB.CRLF) <= 3 && belowA == belowB {
			t.Fatalf("%q and %q show the same screen below the header:\n%s", rawA, rawB, belowA)
		}
	}
	if checked < 1_000 {
		t.Fatalf("only %d pairs were checked", checked)
	}
}

// A line of valid UTF-8 is never shown with a \xNN code, whatever its
// characters and however long it is. Before the fix, a long line of
// characters without width was cut in the middle of a character, and the
// half was shown as an invalid byte.
func TestPropertyValidTextShowsNoInvalidByte(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	mixed := []rune("ab e\u0301\u0300\u0308\u0323\u4e16\u754c\U0001F600\u00e9")
	marks := mixed[4:8]
	for range 200 {
		// Half the lines are a few letters and then only marks without
		// width, so that the place where a long line is cut is on screen.
		pool := mixed
		line := make([]rune, r.IntN(900))
		for i := range line {
			if i == 5 && len(line)%2 == 0 {
				pool = marks
			}
			line[i] = pool[r.IntN(len(pool))]
		}
		s := open(t, string(line)+"\n", minWidth+r.IntN(140), 24)
		if strings.Contains(s.text(), `\x`) {
			t.Fatalf("%q is valid UTF-8 and is shown with an invalid byte:\n%s", string(line), s.text())
		}
	}
}

// Every character that draws nothing, or draws as a space without being
// one, is shown as its code point, so two lines that differ in one never
// look the same. Before the fix, a no-break space, a variation selector, a
// combining grapheme joiner and a Hangul filler were drawn as they are.
func TestPropertyEveryInvisibleCharacterIsShown(t *testing.T) {
	plain := open(t, "key: value\n", 80, 24).text()
	n := 0
	for _, table := range []*unicode.RangeTable{
		unicode.Zs, unicode.Zl, unicode.Zp, unicode.Cf,
		unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector,
	} {
		eachRune(table, func(c rune) {
			if c == ' ' {
				return
			}
			n++
			got := open(t, "key:"+string(c)+" value\n", 80, 24).text()
			if want := fmt.Sprintf("<U+%04X>", c); got == plain || !strings.Contains(got, want) {
				t.Fatalf("%U is not shown as %s:\n%s", c, want, got)
			}
		})
	}
	if n < 500 {
		t.Fatalf("only %d characters were checked", n)
	}
}

func eachRune(table *unicode.RangeTable, f func(rune)) {
	for c := rune(0); c <= unicode.MaxRune; c++ {
		if unicode.Is(table, c) {
			f(c)
		}
	}
}
