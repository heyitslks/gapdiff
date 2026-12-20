// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// screenWithoutTerminal makes run read the keys from input and throw the
// screen away, so a test can run the whole program without a terminal.
func screenWithoutTerminal(t *testing.T, input string, extra ...tea.ProgramOption) {
	t.Helper()
	saved := programOptions
	programOptions = append([]tea.ProgramOption{
		tea.WithInput(strings.NewReader(input)),
		tea.WithOutput(io.Discard),
		tea.WithWindowSize(80, 24),
	}, extra...)
	t.Cleanup(func() { programOptions = saved })
}

// files lists what dir holds, so a test can show what a run left behind.
func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// gapdiff writes no file. Bubble Tea writes a trace to the file TEA_TRACE
// names, and a panic log to the working directory when TEA_DEBUG is true.
func TestRunWritesNoFileWhenTheEnvironmentAsksBubbleTeaForLogs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "service.conf")
	if err := os.WriteFile(file, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	panicOnKey := func(_ tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			panic("a key press panics")
		}
		return msg
	}
	tests := []struct {
		name   string
		extra  []tea.ProgramOption
		code   int
		stdout string
	}{
		{"finished run", nil, 0, "service.conf: identical on both machines\n"},
		{"run that panics", []tea.ProgramOption{tea.WithFilter(panicOnKey)}, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cwd := t.TempDir()
			t.Chdir(cwd)
			t.Setenv("TEA_TRACE", filepath.Join(cwd, "trace.log"))
			t.Setenv("TEA_DEBUG", "true")
			screenWithoutTerminal(t, "sq", tt.extra...)

			var stdout, stderr bytes.Buffer
			code := run([]string{file}, &stdout, &stderr)
			if code != tt.code {
				t.Errorf("exit code = %d, want %d, stderr %q", code, tt.code, stderr.String())
			}
			if stdout.String() != tt.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.stdout)
			}
			if left := files(t, cwd); len(left) > 0 {
				t.Errorf("the run wrote %q, want no file", left)
			}
		})
	}
}
