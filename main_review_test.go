// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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

// A file name can start with -, and gapdiff * passes it as an option. stderr
// names a wrong option with its control characters escaped, so the name
// cannot send a sequence to the terminal.
func TestWrongOptionIsNamedEscaped(t *testing.T) {
	tests := []struct{ arg, line string }{
		{"-\x1b]0;X\a", `gapdiff: flag provided but not defined: -\x1b]0;X\a`},
		{"---\x1b[2J", `gapdiff: bad flag syntax: ---\x1b[2J`},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		if code := run([]string{tt.arg}, &stdout, &stderr); code != 2 {
			t.Errorf("%q: exit code = %d, want 2", tt.arg, code)
		}
		if stdout.Len() > 0 {
			t.Errorf("%q: stdout = %q, want nothing", tt.arg, stdout.String())
		}
		if want := tt.line + "\n\n" + usage; stderr.String() != want {
			t.Errorf("%q: stderr = %q, want %q", tt.arg, stderr.String(), want)
		}
	}
}

// After --, gapdiff takes the next argument as the file, even one named
// like an option, and the help says so.
func TestFileNamedLikeAnOptionIsComparedAfterDoubleDash(t *testing.T) {
	var help, stderr bytes.Buffer
	run([]string{"--help"}, &help, &stderr)
	if !strings.Contains(help.String(), "gapdiff -- <file>") {
		t.Errorf("--help prints %q, want it to show gapdiff -- <file>", help.String())
	}

	t.Chdir(t.TempDir())
	if err := os.WriteFile("--version", []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	screenWithoutTerminal(t, "sq")
	var stdout bytes.Buffer
	stderr.Reset()
	if code := run([]string{"--", "--version"}, &stdout, &stderr); code != 0 {
		t.Errorf("exit code = %d, want 0, stderr %q", code, stderr.String())
	}
	if want := "--version: identical on both machines\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

// load checks the file it opened, not the path, so a path that becomes a
// FIFO after the check cannot block the read. Here the path flips between
// a regular file and a FIFO while load runs.
func TestLoadDoesNotBlockWhenThePathBecomesAFIFO(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no FIFO in the file system")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "reg"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mkfifo := exec.CommandContext(t.Context(), "mkfifo", filepath.Join(dir, "fifo")) //nolint:gosec // G204: the test names the command and its argument.
	if out, err := mkfifo.CombinedOutput(); err != nil {
		t.Skipf("mkfifo: %v %s", err, out)
	}
	path := filepath.Join(dir, "path")
	if err := os.Symlink("reg", path); err != nil {
		t.Fatal(err)
	}

	stop := make(chan struct{})
	swapErr := make(chan error, 1)
	go func() {
		tmp := filepath.Join(dir, "path.tmp")
		for {
			for _, target := range []string{"fifo", "reg"} {
				select {
				case <-stop:
					swapErr <- nil
					return
				default:
				}
				if err := os.Symlink(target, tmp); err != nil {
					swapErr <- err
					return
				}
				if err := os.Rename(tmp, path); err != nil {
					swapErr <- err
					return
				}
			}
		}
	}()

	loaded := make(chan struct{})
	go func() {
		// An error is a safe answer while the path changes under load. macOS 15
		// sometimes fails the open itself with EINVAL. Only blocking is wrong.
		for range 3000 {
			if f, _, err := load(path); err == nil {
				_ = f.Close()
			}
		}
		close(loaded)
	}()
	select {
	case <-loaded:
	case <-time.After(20 * time.Second):
		t.Error("load blocked: it read the path again after the path became a FIFO")
	}
	close(stop)
	if err := <-swapErr; err != nil {
		t.Fatal(err)
	}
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
		{"run that panics", []tea.ProgramOption{tea.WithFilter(panicOnKey)}, 2, ""},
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

// The exit status follows diff and cmp. A run that ends without a result must
// not look like a run that found identical files.
func TestTheExitStatusTellsTheResult(t *testing.T) {
	file := filepath.Join(t.TempDir(), "service.conf")
	if err := os.WriteFile(file, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, keys string
		code       int
		stdout     string
	}{
		{"identical", "sq", 0, "service.conf: identical on both machines\n"},
		{"same lines, different format", "dsq", 1, "service.conf: same lines, different format\n"},
		{"different lines", "dddddddsq", 1, "service.conf: differs in 1 place\n"},
		{"quit before the result", "dq", 2, ""},
		{"quit after undoing the result", "suq", 2, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			screenWithoutTerminal(t, tt.keys)
			var stdout, stderr bytes.Buffer
			if code := run([]string{file}, &stdout, &stderr); code != tt.code {
				t.Errorf("exit code = %d, want %d, stderr %q", code, tt.code, stderr.String())
			}
			if !strings.HasPrefix(stdout.String(), tt.stdout) || (tt.stdout == "" && stdout.Len() > 0) {
				t.Errorf("stdout = %q, want it to start with %q", stdout.String(), tt.stdout)
			}
		})
	}
}

// A file that changes after gapdiff opened it gives no result, whatever the
// people answer after that.
func TestAFileThatChangesWhileGapdiffRunsExitsTwo(t *testing.T) {
	for _, tt := range []struct {
		name, keys string
		change     func(path string) error
	}{
		{"modified in place", "dsq", func(path string) error { return os.WriteFile(path, []byte("a\nB\n"), 0o600) }},
		{"truncated", "dsq", func(path string) error { return os.Truncate(path, 2) }},
		{"modified before an answer that ends the comparison", "sq", func(path string) error { return os.WriteFile(path, []byte("a\nB\n"), 0o600) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "service.conf")
			if err := os.WriteFile(file, []byte("a\nb\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			changed := false
			changeOnFirstKey := func(_ tea.Model, msg tea.Msg) tea.Msg {
				if _, ok := msg.(tea.KeyPressMsg); ok && !changed {
					changed = true
					if err := tt.change(file); err != nil {
						t.Error(err)
					}
				}
				return msg
			}
			screenWithoutTerminal(t, tt.keys, tea.WithFilter(changeOnFirstKey))
			var stdout, stderr bytes.Buffer
			if code := run([]string{file}, &stdout, &stderr); code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if stdout.Len() > 0 {
				t.Errorf("stdout = %q, want nothing", stdout.String())
			}
			if want := fmt.Sprintf("gapdiff: %q: the file changed while gapdiff ran\n", file); stderr.String() != want {
				t.Errorf("stderr = %q, want %q", stderr.String(), want)
			}
		})
	}
}
