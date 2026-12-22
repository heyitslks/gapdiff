// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/heyitslks/gapdiff/internal/text"
)

func TestRunWithoutStartingTheScreen(t *testing.T) {
	dir := t.TempDir()
	unreadable := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(unreadable, []byte("x\n"), 0o000); err != nil {
		t.Fatal(err)
	}

	type invocation struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}
	tests := []invocation{
		{"help", []string{"--help"}, 0, "Usage: gapdiff <file>", ""},
		{"short help", []string{"-h"}, 0, "Usage: gapdiff <file>", ""},
		{"version", []string{"--version"}, 0, "gapdiff ", ""},
		{"licenses", []string{"--licenses"}, 0, "gapdiff, under the Apache License 2.0", ""},
		{"no file", nil, 2, "", "give exactly one file"},
		{"two files", []string{"a", "b"}, 2, "", "give exactly one file"},
		{"unknown flag", []string{"--color"}, 2, "", "flag provided but not defined: -color"},
		{"missing file", []string{filepath.Join(dir, "nope.txt")}, 2, "", `nope.txt": no such file`},
		{"directory", []string{dir}, 2, "", "is a directory, give a file"},
		{"device", []string{os.DevNull}, 2, "", "is not a regular file"},
	}
	// Windows still reads a file with mode 0, and root reads any file.
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		tests = append(tests, invocation{"unreadable file", []string{unreadable}, 2, "", `secret.txt": cannot read: permission denied`})
	}
	// Windows reports a path through a file as a path that does not exist.
	if runtime.GOOS != "windows" {
		tests = append(tests, invocation{"path through a file", []string{filepath.Join(unreadable, "x")}, 2, "", `x": not a directory`})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if code != tt.code {
				t.Errorf("exit code = %d, want %d", code, tt.code)
			}
			if !strings.Contains(stdout.String(), tt.stdout) || (tt.stdout == "" && stdout.Len() > 0) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.stdout)
			}
			if !strings.Contains(stderr.String(), tt.stderr) || (tt.stderr == "" && stderr.Len() > 0) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.stderr)
			}
		})
	}
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestFailedWriteToStdoutExitsTwo(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--version"}, {"--licenses"}} {
		var stderr bytes.Buffer
		if code := run(args, brokenPipe{}, &stderr); code != 2 {
			t.Errorf("%v with a broken stdout: exit code = %d, want 2", args, code)
		}
	}
}

// --licenses prints the three license files that ship next to the binary,
// whole and in this order, so the binary alone carries them.
func TestLicensesPrintsEveryLicenseFileInTheArchive(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--licenses"}, &stdout, &stderr); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stderr.Len() > 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}
	rest := stdout.String()
	for _, name := range []string{"LICENSE", "internal/fingerprint/bip39_english.NOTICE", "THIRD_PARTY_NOTICES"} {
		file, err := fs.ReadFile(os.DirFS("."), name)
		if err != nil {
			t.Fatal(err)
		}
		_, after, found := strings.Cut(rest, string(file))
		if !found {
			t.Fatalf("stdout does not hold %s after the files before it", name)
		}
		rest = after
	}
	if rest != "" {
		t.Errorf("stdout ends with %q after THIRD_PARTY_NOTICES, want nothing", rest)
	}
}

// linesOf is every line of doc, each with an LF.
func linesOf(doc *text.Document) string {
	var b strings.Builder
	doc.Reader().WriteLines(&b, doc.Facts.Lines)
	return b.String()
}

func TestLoadReadsTheLinesAndFormatOfTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.txt")
	if err := os.WriteFile(path, []byte("\xEF\xBB\xBFa\r\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, doc, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if got := linesOf(doc); got != "a\nb\n" {
		t.Errorf("lines = %q, want a and b", got)
	}
	want := text.Facts{LineEnding: text.Mixed, FinalNewline: true, BOM: true, Bytes: 8, Lines: 2}
	if doc.Facts != want {
		t.Errorf("facts = %+v, want %+v", doc.Facts, want)
	}
}

func TestLoadRefusesAFileOverTheSizeLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows gives a file its full size on disk")
	}
	path := filepath.Join(t.TempDir(), "huge.log")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 16_000_000_001); err != nil {
		t.Skipf("no sparse files here: %v", err)
	}
	_, _, err := load(path)
	if err == nil || !strings.Contains(err.Error(), `huge.log" is too large, gapdiff reads at most 16 GB`) {
		t.Errorf("load of 16 GB and 1 byte: error %v, want it to name the limit", err)
	}
}

func TestReadTakesTheFileAtItsSizeWhenOpened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service.conf")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		size int64
		want string
	}{
		{"unchanged file", 4, "a\nb\n"},
		{"file that grew", 2, "a\n"},
		{"file that shrank", 9, "a\nb\n"},
		{"file with no size, as in /proc", 0, "a\nb\n"},
	} {
		f, err := os.Open(path) //nolint:gosec // G304: the test made the path.
		if err != nil {
			t.Fatal(err)
		}
		doc, err := read(f, tt.size)
		if err != nil || linesOf(doc) != tt.want || doc.Facts.Bytes != len(tt.want) {
			t.Errorf("%s: read = %q, %v, want %q", tt.name, linesOf(doc), err, tt.want)
		}
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestWithoutPathKeepsAnErrorThatHoldsNoPath(t *testing.T) {
	plain := errors.New("too large")
	if got := withoutPath(plain); !errors.Is(got, plain) {
		t.Errorf("withoutPath(%v) = %v", plain, got)
	}
	if got := withoutPath(&fs.PathError{Op: "read", Path: "a.txt", Err: plain}); got.Error() != "too large" {
		t.Errorf("withoutPath of a path error = %q, want %q", got, "too large")
	}
}
