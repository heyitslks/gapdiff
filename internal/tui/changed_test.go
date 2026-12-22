// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/text"
	"github.com/heyitslks/gapdiff/internal/tui"
)

// openFile is open for a file on disk, which the test can change.
func openFile(t *testing.T, content string, w, h int) (s *screen, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "config.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path) //nolint:gosec // G304: the test made the path.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	doc, err := text.Open(f, int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	return show(t, doc, w, h), path
}

// changes are ways to change a file while gapdiff has it open.
var changes = map[string]func(t *testing.T, path string){
	"modified in place": func(t *testing.T, path string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // G304: the test made the path.
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteAt([]byte("X"), 100); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	},
	"truncated": func(t *testing.T, path string) {
		t.Helper()
		if err := os.Truncate(path, 100); err != nil {
			t.Fatal(err)
		}
	},
	"emptied": func(t *testing.T, path string) {
		t.Helper()
		if err := os.Truncate(path, 0); err != nil {
			t.Fatal(err)
		}
	},
}

// stopped checks that the screen gives the error and nothing that two people
// could compare or take for a result.
func (s *screen) stopped() {
	s.t.Helper()
	s.contains("No result", "gapdiff stopped: the file changed while gapdiff ran", "q quit")
	fingerprint := regexp.MustCompile(`(?m) (red|orange|yellow|green|cyan|blue|purple|pink) $`)
	if fingerprint.MatchString(s.text()) || strings.Contains(s.text(), "Step") {
		s.t.Errorf("the screen still shows a step:\n%s", s.text())
	}
	if m, ok := s.m.(tui.Model); !ok || m.Result() != "" || m.Outcome() != 0 {
		s.t.Errorf("there is a result: %q", s.result())
	}
	s.fits()
}

// Once a read meets a change of the file, in whatever round and whatever the
// key was, nobody may see a fingerprint or a result again.
func TestAFileThatChangesStopsEveryRound(t *testing.T) {
	d6 := []string{"d", "d", "d", "d", "d", "d"}
	walks := map[string][]string{
		"bytes":        nil,
		"rest":         {"d"},
		"search":       {"d", "d"},
		"realign":      d6,
		"typing words": append(d6[:len(d6):len(d6)], "/", "z", "o", "o"),
		"identical":    {"s"},
		"format only":  {"d", "s"},
		"differs":      append(d6[:len(d6):len(d6)], "G", "s"),
	}
	for round, keys := range walks {
		for how, change := range changes {
			// Help shows no line of the file, so only closing it reads the file.
			for _, then := range [][]string{{"s"}, {"d"}, {"u"}, {"j"}, {"?", "?"}, {"enter"}} {
				t.Run(round+", "+how+", then "+strings.Join(then, " "), func(t *testing.T) {
					s, path := openFile(t, lines(30), 80, 24)
					s.press(keys...).contains("Step")
					change(t, path)
					s.press(then...)
					s.stopped()
					before := s.raw()
					for _, k := range fuzzKeys {
						if k == "q" {
							continue
						}
						if s.press(k); s.raw() != before {
							t.Fatalf("%s changed the screen to:\n%s", k, s.text())
						}
					}
					for _, quit := range []tea.KeyPressMsg{{Text: "q", Code: 'q'}, {Code: 'c', Mod: tea.ModCtrl}} {
						if _, cmd := s.m.Update(quit); cmd == nil {
							t.Errorf("%s does not quit", quit)
						}
					}
				})
			}
		}
	}
}

// Drawing reads the file too, so a change can show up without a key.
func TestAChangeThatOnlyDrawingMeetsStopsTheScreen(t *testing.T) {
	for how, change := range changes {
		t.Run(how, func(t *testing.T) {
			s, path := openFile(t, lines(30), 80, 24)
			s.press("s").contains("I D E N T I C A L")
			change(t, path)
			s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: 60, Height: 16})
			s.w, s.h = 60, 16
			s.stopped()
		})
	}
}

// A file that only grows still holds the bytes that were read, and a log that
// a program writes to can be compared at the size it had.
func TestAFileThatGrowsIsNoError(t *testing.T) {
	s, path := openFile(t, lines(30), 80, 24)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0) //nolint:gosec // G304: the test made the path.
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("one more line\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	s.press("d").contains("Step 2", "30 lines")
	s.press("s").contains("Step 3", "Same lines.", "Lines            30")
}

// Every line is drawn from its head alone. A long line, or one with blanks
// past the edge of the screen, must look as it does when it is all there.
func TestALineThatCrossesChunksLooksLikeAnyOther(t *testing.T) {
	const chunk = 256 << 10
	for name, line := range map[string]string{
		"text":            strings.Repeat("0123456789", 20),
		"blanks at end":   "key:" + strings.Repeat(" ", 30),
		"control bytes":   strings.Repeat("\x1b[2J", 10),
		"wide characters": strings.Repeat("\u4e16", 60),
	} {
		row := func(content string) string {
			s := open(t, content, 80, 24)
			for _, l := range strings.Split(s.press("d", "d", "d", "d", "d", "d", "j").text(), "\n") {
				if strings.Contains(l, "▶") {
					return l
				}
			}
			t.Fatalf("%s: no cursor:\n%s", name, s.text())
			return ""
		}
		want := row("x\n" + line + "\nlast\n")
		for before := range len(line) + 2 {
			if got := row(strings.Repeat("x", chunk-before-1) + "\n" + line + "\nlast\n"); got != want {
				t.Fatalf("%s, %d bytes before the end of the chunk:\ngot  %q\nwant %q", name, before, got, want)
			}
		}
	}
}
