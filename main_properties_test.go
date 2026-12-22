// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/text"
)

// hostileText holds runes a terminal acts on or shows in a misleading way:
// C0 and C1 controls, DEL, bidi and other format characters, line
// separators, and bytes that are not UTF-8.
var hostileText = []string{
	"\x00", "\x07", "\x08", "\t", "\n", "\r", "\x1b", "\x1b[2J", "\x1b]0;x\x07", "\x7f",
	"\u0085", "\u009b", "\u200b", "\u202e", "\u2028", "\ufeff", "\xff", "\xc3",
}

// Property, guarding e0b32a7 (#15), where an option gapdiff does not know
// was echoed to stderr with its control characters: for any arguments that
// start with -, mixing option letters with hostile runes, stderr holds
// only valid UTF-8 that is printable or a newline, and ends with the help
// unless it is about the one file that the arguments name.
func TestPropertyStderrIsPrintableForAnyOption(t *testing.T) {
	// A file named after the arguments must not exist and start the screen.
	t.Chdir(t.TempDir())
	rng := rand.New(rand.NewPCG(15, 0xe0b32a7)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	plain := []string{"x", "=", "-", "version", "licenses", "h"}
	arg := func() string {
		var b strings.Builder
		b.WriteString([]string{"-", "--", "---"}[rng.IntN(3)])
		for range 1 + rng.IntN(5) {
			if rng.IntN(2) == 0 {
				b.WriteString(hostileText[rng.IntN(len(hostileText))])
			} else {
				b.WriteString(plain[rng.IntN(len(plain))])
			}
		}
		return b.String()
	}
	for c := range 2000 {
		args := []string{arg()}
		if rng.IntN(3) == 0 {
			args = append(args, arg())
		}
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		got := stderr.String()
		if !utf8.ValidString(got) {
			t.Fatalf("case %d: %q: stderr is not valid UTF-8: %q", c, args, got)
		}
		for _, r := range got {
			if r != '\n' && !strconv.IsPrint(r) {
				t.Fatalf("case %d: %q: stderr sends %U to the terminal: %q", c, args, r, got)
			}
		}
		if code == 2 && !strings.HasSuffix(got, usage) && !strings.HasPrefix(got, `gapdiff: "`) {
			t.Fatalf("case %d: %q: exit code 2, stderr %q, want it to end with the help", c, args, got)
		}
	}
}

// Property, guarding e0b32a7 (#15), where Bubble Tea wrote a trace file
// with the compared text when TEA_TRACE or TEA_DEBUG was set: for any
// values of the two, any keys and a run that ends or panics, gapdiff
// writes no file, neither in the working directory nor where TEA_TRACE
// points.
func TestPropertyRunWritesNoFileForAnyLogSettings(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 0x7ea)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	file := filepath.Join(t.TempDir(), "service.conf")
	if err := os.WriteFile(file, []byte("secret: hunter2\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	panicOnKey := func(_ tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			panic("a key press panics")
		}
		return msg
	}
	for c := range 30 {
		t.Run(strconv.Itoa(c), func(t *testing.T) {
			cwd, elsewhere := t.TempDir(), t.TempDir()
			t.Chdir(cwd)
			trace := []string{"", "trace.log", filepath.Join(cwd, "t.log"), filepath.Join(elsewhere, "t.log")}[rng.IntN(4)]
			debug := []string{"", "true", "1", "TRUE", "t", "false"}[rng.IntN(6)]
			t.Setenv("TEA_TRACE", trace)
			t.Setenv("TEA_DEBUG", debug)
			var keys strings.Builder
			for range rng.IntN(8) {
				keys.WriteString([]string{"s", "d", "u", "j", "?"}[rng.IntN(5)])
			}
			keys.WriteString("q")
			var extra []tea.ProgramOption
			panics := rng.IntN(6) == 0
			if panics {
				extra = append(extra, tea.WithFilter(panicOnKey))
			}
			screenWithoutTerminal(t, keys.String(), extra...)

			var stdout, stderr bytes.Buffer
			code := run([]string{file}, &stdout, &stderr)
			want := 1
			switch {
			case stdout.Len() == 0:
				want = 2
			case strings.Contains(stdout.String(), "identical"):
				want = 0
			}
			if panics && stdout.Len() > 0 {
				t.Errorf("a run that panics printed %q", stdout.String())
			}
			if code != want {
				t.Errorf("exit code = %d, want %d, stderr %q", code, want, stderr.String())
			}
			for _, dir := range []string{cwd, elsewhere} {
				if left := files(t, dir); len(left) > 0 {
					t.Errorf("TEA_TRACE=%q TEA_DEBUG=%q keys %q: the run wrote %q in %s, want no file", trace, debug, keys.String(), left, dir)
				}
			}
		})
	}
}

// Property, guarding e0b32a7 (#15), where load checked a path and opened
// it again by name, so a FIFO could block it: for any path that names a
// regular file of any bytes, directly or through symlinks, load returns at
// once what text.Load makes of those bytes, and for any path that names
// anything else (a directory, a FIFO, a device, a dangling or missing
// path) it returns at once with an error.
func TestPropertyLoadReadsRegularFilesAndRefusesTheRestAtOnce(t *testing.T) {
	dir := t.TempDir()
	rng := rand.New(rand.NewPCG(15, 0xf1f0)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	// The things a path can name, other than a regular file.
	others := []string{filepath.Join(dir, "dir"), os.DevNull, filepath.Join(dir, "missing")}
	if err := os.Mkdir(others[0], 0o750); err != nil {
		t.Fatal(err)
	}
	links := runtime.GOOS != "windows"
	if links {
		fifo := filepath.Join(dir, "fifo")
		mkfifo := exec.CommandContext(t.Context(), "mkfifo", fifo) //nolint:gosec // G204: the test names the command and its argument.
		if out, err := mkfifo.CombinedOutput(); err != nil {
			t.Fatalf("mkfifo: %v %s", err, out)
		}
		others = append(others, fifo)
	}
	for c := range 300 {
		var target string
		var content []byte
		regular := rng.IntN(2) == 0
		if regular {
			content = make([]byte, rng.IntN(2<<10))
			for i := range content {
				content[i] = []byte("ab\r\n\xef\xbb\xbf\x00")[rng.IntN(8)]
			}
			target = filepath.Join(dir, "file"+strconv.Itoa(c))
			if err := os.WriteFile(target, content, 0o600); err != nil {
				t.Fatal(err)
			}
		} else {
			target = others[rng.IntN(len(others))]
		}
		path := target
		depth := rng.IntN(3)
		if !links {
			depth = 0
		}
		for i := range depth {
			link := filepath.Join(dir, "link"+strconv.Itoa(c)+"-"+strconv.Itoa(i))
			if err := os.Symlink(path, link); err != nil {
				t.Fatal(err)
			}
			path = link
		}

		type loaded struct {
			file *os.File
			doc  *text.Document
			err  error
		}
		done := make(chan loaded, 1)
		go func() {
			f, doc, err := load(path)
			done <- loaded{f, doc, err}
		}()
		var got loaded
		select {
		case got = <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("case %d: load(%s), which names %s, blocked", c, path, target)
		}
		switch {
		case regular && got.err != nil:
			t.Fatalf("case %d: load(%s), a regular file: %v", c, path, got.err)
		case regular:
			want := text.Load(content)
			if got.doc.Facts != want.Facts || !slices.Equal(got.doc.CRLF, want.CRLF) || linesOf(got.doc) != linesOf(want) {
				t.Fatalf("case %d: load(%s) has facts %+v and lines %q, want those of %q", c, path, got.doc.Facts, linesOf(got.doc), content)
			}
			if err := got.file.Close(); err != nil {
				t.Fatal(err)
			}
		case got.err == nil:
			t.Fatalf("case %d: load(%s), which names %s, gave no error, want one", c, path, target)
		}
	}
}
