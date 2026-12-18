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
		fmt.Fprint(stdout, usage)
		return 0
	case err != nil:
		fmt.Fprint(stderr, usage)
		return 2
	case *showVersion:
		fmt.Fprintln(stdout, "gapdiff", version())
		return 0
	case flags.NArg() != 1:
		fmt.Fprint(stderr, "gapdiff: give exactly one file\n\n", usage)
		return 2
	}

	path := flags.Arg(0)
	doc, err := load(path)
	if err != nil {
		fmt.Fprintln(stderr, "gapdiff:", err)
		return 1
	}
	final, err := tea.NewProgram(tui.New(filepath.Base(path), doc)).Run()
	if err != nil {
		fmt.Fprintln(stderr, "gapdiff:", err)
		return 1
	}
	fmt.Fprint(stdout, final.(tui.Model).Result())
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
	raw, err := os.ReadFile(path)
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
