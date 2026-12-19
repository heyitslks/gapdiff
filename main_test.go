package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
		{"no file", nil, 2, "", "give exactly one file"},
		{"two files", []string{"a", "b"}, 2, "", "give exactly one file"},
		{"unknown flag", []string{"--color"}, 2, "", "flag provided but not defined: -color"},
		{"missing file", []string{filepath.Join(dir, "nope.txt")}, 1, "", `nope.txt": no such file`},
		{"directory", []string{dir}, 1, "", "is a directory, give a file"},
		{"device", []string{os.DevNull}, 1, "", "is not a regular file"},
	}
	// Windows still reads a file with mode 0, and root reads any file.
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		tests = append(tests, invocation{"unreadable file", []string{unreadable}, 1, "", `secret.txt": cannot read: permission denied`})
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

func TestFailedWriteToStdoutExitsOne(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--version"}} {
		var stderr bytes.Buffer
		if code := run(args, brokenPipe{}, &stderr); code != 1 {
			t.Errorf("%v with a broken stdout: exit code = %d, want 1", args, code)
		}
	}
}
