// Command gapdiff compares a text file across an airgap. Two people run it
// on their own copies and read a colour and three words to each other.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/text"
	"github.com/heyitslks/gapdiff/internal/tui"
)

const usage = `Usage: gapdiff <file>

gapdiff tells two people whether a text file is the same on two machines
that share no data channel, and where it differs. Each person runs gapdiff
on their own copy. At every step both screens show a colour and three
words. Read them to each other. Both press s if they match, d if not.

Options:
  -h, --help   show this help
  --version    print the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gapdiff", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {}
	showVersion := flags.Bool("version", false, "")
	err := flags.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return say(stdout, usage)
	case err != nil:
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	case *showVersion:
		return say(stdout, "gapdiff "+version()+"\n")
	case flags.NArg() != 1:
		_, _ = fmt.Fprint(stderr, "gapdiff: give exactly one file\n\n", usage)
		return 2
	}

	path := flags.Arg(0)
	doc, err := load(path)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gapdiff:", err)
		return 1
	}
	final, err := tea.NewProgram(tui.New(filepath.Base(path), doc)).Run()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gapdiff:", err)
		return 1
	}
	return say(stdout, final.(tui.Model).Result()) //nolint:forcetypeassert // tui.Model.Update only returns a tui.Model, so a panic here is a bug in tui.
}

// say writes what the user asked for to stdout. A failed write, such as to a
// full disk, exits 1, because the user did not get it. Messages to stderr are
// written with nowhere left to report a failure.
func say(stdout io.Writer, s string) int {
	if _, err := io.WriteString(stdout, s); err != nil {
		return 1
	}
	return 0
}

func load(path string) (text.Document, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return text.Document{}, fmt.Errorf("%q: no such file", path)
	case err != nil:
		return text.Document{}, fmt.Errorf("%q: %w", path, errors.Unwrap(err))
	case info.IsDir():
		return text.Document{}, fmt.Errorf("%q is a directory, give a file", path)
	case !info.Mode().IsRegular():
		return text.Document{}, fmt.Errorf("%q is not a regular file", path)
	}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: reading the file named on the command line is the program's job.
	if err != nil {
		return text.Document{}, fmt.Errorf("%q: cannot read: %w", path, errors.Unwrap(err))
	}
	return text.Load(raw), nil
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}
