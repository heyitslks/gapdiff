// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

//go:build ignore

// mutants shows that the exhaustive check can fail. It copies the working
// tree to a temporary directory, breaks the real code there in one way at a
// time, runs the check with small bounds, and requires the named property to
// be reported as violated. The working tree is never changed.
//
//	go run .claude/skills/prove-session/mutants.go
package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type mutant struct {
	name     string
	property string
	file     string
	nth      int
	old, new string
	what     string
}

const (
	session     = "internal/session/session.go"
	fingerprint = "internal/fingerprint/fingerprint.go"
	reader      = "internal/text/reader.go"
)

var mutants = []mutant{
	{
		name: "lines-run-together", property: "P0", file: fingerprint, nth: 1,
		old:  "\tr.WriteLines(h, n)\n",
		new:  "\tvar b strings.Builder\n\tr.WriteLines(&b, n)\n\th.Write([]byte(strings.ReplaceAll(b.String(), \"\\n\", \"\")))\n",
		what: "a leaf hashes its lines without the LFs between them",
	},
	{
		name: "partial-leaf-dropped", property: "P0", file: fingerprint, nth: 1,
		old:  "if from, _ := l.span(n); from < l.anchor+k {",
		new:  "if from, _ := l.span(n); from < 0 {",
		what: "a search step leaves out the lines after its last full leaf",
	},
	{
		name: "leaves-from-file-start", property: "P3", file: fingerprint, nth: 1,
		old:  "\tfrom = l.anchor + i*leafLines\n\treturn from, min(",
		new:  "\tfrom = (l.anchor/leafLines + i) * leafLines\n\treturn max(from, l.anchor), min(",
		what: "leaves end at multiples of 1024 lines of the file, not of the lines after the anchor",
	},
	{
		name: "leaves-of-old-anchor", property: "P0", file: session, nth: 1,
		old:  "if s.leaves == nil || s.leavesAnchor != anchor {",
		new:  "if s.leaves == nil {",
		what: "the rounds after a place show the fingerprints of the rounds before it",
	},
	{
		name: "sides-fall-out-of-step", property: "P1", file: session, nth: 1,
		old:  "\tcase gallopRound:\n\t\tk := r.k()\n\t\tif v == Same {",
		new:  "\tcase gallopRound:\n\t\tk := r.k()\n\t\tif v == Same || s.doc.Facts.Lines == 0 {",
		what: "an empty file treats every doubling round as answered s",
	},
	{
		name: "search-loops", property: "P2", file: session, nth: 1,
		old:  "return at(narrow(r.anchor, k, r.hi))",
		new:  "return at(narrow(r.anchor, r.lo, r.hi))",
		what: "a halving round answered s does not move its lower bound",
	},
	{
		name: "search-never-ends", property: "P2", file: session, nth: 1,
		old:  "\t\t\tif _, _, cut := s.span(r.anchor, k); cut {\n\t\t\t\treturn restIdentical()\n\t\t\t}\n\t\t\treturn at(gallopRound{r.anchor, k})",
		new:  "\t\t\treturn at(gallopRound{r.anchor, k})",
		what: "a doubling round answered s keeps doubling past the end of the file",
	},
	{
		name: "search-stops-early", property: "P3", file: session, nth: 1,
		old:  "if different == same+1 {",
		new:  "if different <= same+2 {",
		what: "narrow() stops one halving too soon",
	},
	{
		name: "wrong-verdict", property: "P3", file: session, nth: 1,
		old:  "return at(doneRound{Identical})",
		new:  "return at(doneRound{FormatOnly})",
		what: "equal bytes are reported as a format difference",
	},
	{
		name: "cr-kept", property: "P3", file: reader, nth: 1,
		old:  "w.Write(b[:i])",
		new:  "w.Write(b[:i+1])",
		what: "WriteLines() keeps the CR of a CRLF line ending",
	},
	{
		name: "place-loses-lines", property: "P4", file: session, nth: 1,
		old:  "Hunk{r.start, r.cursor}",
		new:  "Hunk{r.start, r.start}",
		what: "a recorded place ends where it starts",
	},
	{
		name: "end-of-file-unreachable", property: "P5", file: session, nth: 1,
		old:  "min(max(r.cursor+delta, r.start), s.doc.Facts.Lines)",
		new:  "min(max(r.cursor+delta, r.start), max(r.start, s.doc.Facts.Lines-1))",
		what: "the realign cursor cannot move past the last line",
	},
	{
		name: "undo-forgets", property: "P6", file: session, nth: 1,
		old:  "\ts.enter(s.history[len(s.history)-1])\n",
		new:  "\ts.enter(s.now)\n",
		what: "Undo() drops a step without restoring it",
	},
	{
		name: "cursor-leaves-file", property: "P7", file: session, nth: 1,
		old:  "min(max(r.cursor+delta, r.start), s.doc.Facts.Lines)",
		new:  "r.cursor + delta",
		what: "the realign cursor is not kept inside the file",
	},
	{
		name: "find-misses-the-end", property: "P8", file: fingerprint, nth: 1,
		old:  "n := lines + 1 - from",
		new:  "n := lines - from",
		what: "Find() does not look at the end of the file",
	},
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && rel != "." {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

func replaceNth(s, old, new string, nth int) (string, bool) {
	at := 0
	for i := 1; ; i++ {
		j := strings.Index(s[at:], old)
		if j < 0 {
			return s, false
		}
		at += j
		if i == nth {
			return s[:at] + new + s[at+len(old):], true
		}
		at += len(old)
	}
}

var violated = regexp.MustCompile(`(P\d) VIOLATED: (.*)`)

func check(dir string) (string, bool) {
	cmd := exec.Command("go", "test", "-tags", "exhaustive", "-count=1", "-run", "^TestExhaustive", "./internal/session")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GAPDIFF_PROVE_LEN=5", "GAPDIFF_PROVE_ONE=20", "GAPDIFF_PROVE_TWO=6", "GAPDIFF_PROVE_KEYS=4")
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if _, err := os.Stat(filepath.Join(root, session)); err != nil {
		fmt.Fprintln(os.Stderr, "run this from the repository root")
		os.Exit(2)
	}
	dir, err := os.MkdirTemp("", "gapdiff-mutants-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if err := copyTree(root, dir); err != nil {
		panic(err)
	}

	if out, ok := check(dir); !ok {
		fmt.Println("The check fails on the unbroken code. Fix that first.")
		fmt.Println(out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	fmt.Println("unbroken code: check passes")

	bad := 0
	for _, m := range mutants {
		path := filepath.Join(dir, m.file)
		orig, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		broken, found := replaceNth(string(orig), m.old, m.new, m.nth)
		if !found {
			fmt.Printf("STALE     %-24s %s no longer contains the text this break replaces\n", m.name, m.file)
			bad++
			continue
		}
		os.WriteFile(path, []byte(broken), 0o644)
		out, ok := check(dir)
		os.WriteFile(path, orig, 0o644)

		got := violated.FindStringSubmatch(out)
		switch {
		case ok:
			fmt.Printf("MISSED    %-24s expected %s, the check passed. Break: %s\n", m.name, m.property, m.what)
			bad++
		case got == nil:
			fmt.Printf("NO REPORT %-24s the run failed without naming a property:\n%s\n", m.name, out)
			bad++
		case got[1] != m.property:
			fmt.Printf("OTHER     %-24s expected %s, got %s: %s\n", m.name, m.property, got[1], got[2])
			bad++
		default:
			fmt.Printf("caught    %-24s %s: %s\n", m.name, got[1], got[2])
		}
	}
	if bad > 0 {
		os.RemoveAll(dir)
		os.Exit(1)
	}
	fmt.Printf("all %d breaks caught, each by the property it targets\n", len(mutants))
}
