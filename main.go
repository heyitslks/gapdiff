// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Command gapdiff compares a text file across an airgap. Two people run it
// on their own copies and read a colour and three words to each other.
package main

import (
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/heyitslks/gapdiff/internal/session"
	"github.com/heyitslks/gapdiff/internal/text"
	"github.com/heyitslks/gapdiff/internal/tui"
)

const usage = `Usage: gapdiff <file>
       gapdiff -- <file>

gapdiff tells two people whether a text file is the same on two machines
that share no data channel, and where it differs. Each person runs gapdiff
on their own copy. At every step both screens show a colour and three
words. Read them to each other. Both press s if they match, d if not.

Options:
  -h, --help   show this help
  --version    print the version
  --licenses   print the licenses of gapdiff and of the code it contains
  --           take the next argument as the file, even if it starts with -

Exit status: 0 if the files are identical, 1 if they differ, 2 if there is
no result, because of an error or because you quit before the end.
`

// The exit statuses are those of diff and cmp, so a script can branch on the
// result.
const (
	exitIdentical = 0
	exitDiffers   = 1
	exitNoResult  = 2
)

// The licenses of everything in the binary. People often copy only the
// binary across an airgap, so it carries them itself.
var (
	//go:embed LICENSE
	license string
	//go:embed internal/fingerprint/bip39_english.NOTICE
	wordListNotice string
	//go:embed THIRD_PARTY_NOTICES
	thirdPartyNotices string
)

// licenses is what --licenses prints: one part per file, each under a title.
func licenses() string {
	var b strings.Builder
	for i, part := range []struct{ title, text string }{
		{"gapdiff, under the Apache License 2.0", license},
		{"The BIP 39 English word list in gapdiff, under the MIT License", wordListNotice},
		{"The code from other projects in gapdiff", thirdPartyNotices},
	} {
		if i > 0 {
			b.WriteString("\n")
		}
		rule := strings.Repeat("=", 80) + "\n"
		fmt.Fprintf(&b, "%s%s\n%s\n%s", rule, part.title, rule, part.text)
	}
	return b.String()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// programOptions are added to the options run starts the screen with. Tests
// set them to run the screen without a terminal.
var programOptions []tea.ProgramOption

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gapdiff", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	showVersion := flags.Bool("version", false, "")
	showLicenses := flags.Bool("licenses", false, "")
	err := flags.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return say(stdout, usage)
	case err != nil:
		// The error holds the argument as typed, and a file name can start
		// with -. Escape it as %q does, without the quotes.
		msg := strconv.Quote(err.Error())
		_, _ = fmt.Fprintf(stderr, "gapdiff: %s\n\n%s", msg[1:len(msg)-1], usage)
		return exitNoResult
	case *showVersion:
		return say(stdout, "gapdiff "+version()+"\n")
	case *showLicenses:
		return say(stdout, licenses())
	case flags.NArg() != 1:
		_, _ = fmt.Fprint(stderr, "gapdiff: give exactly one file\n\n", usage)
		return exitNoResult
	}

	path := flags.Arg(0)
	doc, err := load(path)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gapdiff:", err)
		return exitNoResult
	}
	// Bubble Tea writes a trace to the file TEA_TRACE names, and a panic log
	// when TEA_DEBUG is true. No option turns either off, and gapdiff writes
	// no file.
	_ = os.Unsetenv("TEA_TRACE")
	_ = os.Unsetenv("TEA_DEBUG")
	final, err := tea.NewProgram(tui.New(filepath.Base(path), doc), programOptions...).Run()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gapdiff:", err)
		return exitNoResult
	}
	m := final.(tui.Model) //nolint:forcetypeassert // tui.Model.Update only returns a tui.Model, so a panic here is a bug in tui.
	if code := say(stdout, m.Result()); code != 0 {
		return code
	}
	switch m.Outcome() {
	case session.Identical:
		return exitIdentical
	case session.FormatOnly, session.Differs:
		return exitDiffers
	default:
		return exitNoResult
	}
}

// say writes what the user asked for to stdout. A failed write, such as to a
// full disk, exits 2, because the user did not get it. Messages to stderr are
// written with nowhere left to report a failure.
func say(stdout io.Writer, s string) int {
	if _, err := io.WriteString(stdout, s); err != nil {
		return exitNoResult
	}
	return 0
}

// maxFileSize refuses a file that no memory holds, such as a sparse file of
// many terabytes, with a message instead of a crash. A smaller file can still
// need more memory than this machine has.
const maxFileSize = 16e9

// load opens path once and checks the file it opened, so the path cannot
// change between the check and the read. O_NONBLOCK keeps the open from
// waiting for a writer when path is a FIFO. Windows ignores the flag, and
// opening a named pipe there does not wait.
func load(path string) (text.Document, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) //nolint:gosec // G304: reading the file named on the command line is the program's job.
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return text.Document{}, fmt.Errorf("%q: no such file", path)
	case errors.Is(err, fs.ErrPermission):
		return text.Document{}, fmt.Errorf("%q: cannot read: %w", path, withoutPath(err))
	case err != nil:
		return text.Document{}, fmt.Errorf("%q: %w", path, withoutPath(err))
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	switch {
	case err != nil:
		return text.Document{}, fmt.Errorf("%q: %w", path, withoutPath(err))
	case info.IsDir():
		return text.Document{}, fmt.Errorf("%q is a directory, give a file", path)
	case !info.Mode().IsRegular():
		return text.Document{}, fmt.Errorf("%q is not a regular file", path)
	case info.Size() > maxFileSize:
		return text.Document{}, fmt.Errorf("%q is too large, gapdiff reads at most %d GB", path, int64(maxFileSize/1e9))
	}
	raw, err := read(f, info.Size())
	if err != nil {
		return text.Document{}, fmt.Errorf("%q: cannot read: %w", path, withoutPath(err))
	}
	return text.Load(raw), nil
}

// read reads the size bytes that the file had when it was opened. Following
// a file that still grows would copy it into a larger buffer. Linux gives
// size 0 for a file it makes up on the fly, such as those in /proc, so a file
// of size 0 is read to its end.
func read(f io.Reader, size int64) ([]byte, error) {
	if size > 0 {
		f = io.LimitReader(f, size)
	}
	raw := bytes.NewBuffer(make([]byte, 0, size+bytes.MinRead))
	_, err := raw.ReadFrom(f)
	return raw.Bytes(), err
}

// withoutPath drops the operation and the path that package os puts before
// an error, because load's messages name the path themselves.
func withoutPath(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Err
	}
	return err
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}
