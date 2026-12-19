// Command harness drives real gapdiff processes in pseudo-terminals. It reads
// only what a person would see on the screen and types only keys a person
// could type.
//
//	harness pair <gapdiff> <fileA> <fileB> <cols> <rows> <outdir>
//	harness keys <gapdiff> <file> <cols> <rows> <outdir> [key ...]
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

type term struct {
	name string
	cmd  *exec.Cmd
	pty  *os.File
	mu   sync.Mutex
	emu  *vt.Emulator
	done chan struct{}
	keys int
}

var started []*term

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	for _, t := range started {
		select {
		case <-t.done:
		default:
			t.cmd.Process.Kill()
		}
	}
	os.Exit(1)
}

func start(name, bin, file string, w, h int) *term {
	cmd := exec.Command(bin, file)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
	if err != nil {
		fail("start %s: %v", bin, err)
	}
	t := &term{name: name, cmd: cmd, pty: f, emu: vt.NewEmulator(w, h), done: make(chan struct{})}
	started = append(started, t)
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				t.mu.Lock()
				t.emu.Write(buf[:n])
				t.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	go io.Copy(f, t.emu)
	go func() { cmd.Wait(); close(t.done) }()
	return t
}

func (t *term) exited() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (t *term) screen() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.emu.String()
}

func (t *term) press(k string) {
	t.keys++
	if _, err := t.pty.Write([]byte(k)); err != nil {
		fail("%s: write key: %v", t.name, err)
	}
}

func (t *term) waitFor(what string, ok func(screen) bool) screen {
	deadline := time.Now().Add(10 * time.Second)
	last := ""
	for time.Now().Before(deadline) {
		raw := t.screen()
		if raw == last {
			if s := parse(raw); ok(s) {
				return s
			}
		}
		last = raw
		time.Sleep(25 * time.Millisecond)
	}
	fail("%s: timed out waiting for %s. Screen:\n%s", t.name, what, t.screen())
	return screen{}
}

// quiet waits until the screen has not changed for 200ms or the process has
// exited, whichever comes first.
func (t *term) quiet() string {
	deadline := time.Now().Add(5 * time.Second)
	last, same := t.screen(), 0
	for time.Now().Before(deadline) && same < 8 {
		time.Sleep(25 * time.Millisecond)
		raw := t.screen()
		if raw == last {
			same++
		} else {
			last, same = raw, 0
		}
	}
	return last
}

type screen struct {
	raw         string
	step        int
	kind        string
	fingerprint string
	cursor      int
}

var (
	stepRe   = regexp.MustCompile(`Step (\d+)`)
	cursorRe = regexp.MustCompile(`^▶\s+(\d+|\(end of file\))`)
	gapRe    = regexp.MustCompile(`\s{3,}`)
	colours  = map[string]bool{"RED": true, "ORANGE": true, "YELLOW": true, "GREEN": true, "CYAN": true, "BLUE": true, "PURPLE": true, "PINK": true}
)

const endOfFile = 1 << 30

func unspace(s string) string {
	var words []string
	for _, w := range gapRe.Split(strings.TrimSpace(s), -1) {
		words = append(words, strings.ReplaceAll(w, " ", ""))
	}
	return strings.Join(words, " ")
}

func parse(raw string) screen {
	s := screen{raw: raw, cursor: -1}
	if m := stepRe.FindStringSubmatch(raw); m != nil {
		s.step, _ = strconv.Atoi(m[1])
	}
	lines := strings.Split(raw, "\n")
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, "Whole file, exact bytes"):
			s.kind = "bytes"
		case strings.HasPrefix(l, "Every"):
			s.kind = "rest"
		case strings.HasPrefix(l, "Line"), strings.HasPrefix(l, "The lines after"), strings.HasPrefix(l, "The first lines"):
			if s.kind == "" {
				s.kind = "search"
			}
		case strings.HasPrefix(l, "Move to where both files agree again"):
			s.kind = "realign"
		case strings.HasPrefix(l, "Result"):
			s.kind = "done"
		}
		if m := cursorRe.FindStringSubmatch(l); m != nil {
			s.cursor = endOfFile
			if n, err := strconv.Atoi(m[1]); err == nil {
				s.cursor = n
			}
		}
		if colours[unspace(l)] && s.fingerprint == "" {
			for _, next := range lines[i+1:] {
				if strings.TrimSpace(next) != "" {
					s.fingerprint = unspace(l) + " " + unspace(next)
					break
				}
			}
		}
	}
	return s
}

func both(a, b *term, k string) {
	a.press(k)
	b.press(k)
}

func settle(a, b *term, step int) (screen, screen) {
	ok := func(s screen) bool {
		return s.step == step && s.kind != "" && (s.kind == "done" || s.fingerprint != "")
	}
	return a.waitFor(fmt.Sprintf("step %d", step), ok), b.waitFor(fmt.Sprintf("step %d", step), ok)
}

func home(t *term) screen {
	t.press("g")
	return t.waitFor("cursor at start", func(s screen) bool {
		return s.kind == "realign" && s.cursor >= 0 && s.fingerprint != "" && !strings.Contains(s.raw, "≠")
	})
}

func down(t *term, s screen) screen {
	at := s.cursor
	t.press("j")
	return t.waitFor("cursor to move", func(x screen) bool { return x.cursor != at && x.cursor >= 0 && x.fingerprint != "" })
}

func windows(t *term) []string {
	s := home(t)
	var fps []string
	for {
		fps = append(fps, s.fingerprint)
		if s.cursor == endOfFile {
			return fps
		}
		s = down(t, s)
	}
}

func moveTo(t *term, offset int) screen {
	s := home(t)
	for range offset {
		s = down(t, s)
	}
	return s
}

func writer(out string) func(name, s string) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		fail("%v", err)
	}
	return func(name, s string) {
		if err := os.WriteFile(out+"/"+name, []byte(s+"\n"), 0o644); err != nil {
			fail("%v", err)
		}
	}
}

func blockColours(t *term, transcript *strings.Builder) {
	for y, l := range strings.Split(t.screen(), "\n") {
		if !colours[unspace(l)] {
			continue
		}
		t.mu.Lock()
		pad := t.emu.CellAt(0, y)
		c := t.emu.CellAt(len(l)-len(strings.TrimLeft(l, " ")), y)
		t.mu.Unlock()
		if pad.Style.Bg == nil || c.Style.Bg == nil || c.Style.Fg == nil {
			fmt.Fprintf(transcript, "%s block: %s has NO background colour\n", t.name, unspace(l))
			return
		}
		pr, pg, pb, _ := pad.Style.Bg.RGBA()
		r, g, bl, _ := c.Style.Bg.RGBA()
		fr, fg, fb, _ := c.Style.Fg.RGBA()
		fmt.Fprintf(transcript, "%s block: %s, column 0 background #%02X%02X%02X, text cell background #%02X%02X%02X, text #%02X%02X%02X\n",
			t.name, unspace(l), pr>>8, pg>>8, pb>>8, r>>8, g>>8, bl>>8, fr>>8, fg>>8, fb>>8)
		return
	}
}

func waitExit(t *term) int {
	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
		fail("%s did not quit", t.name)
	}
	time.Sleep(100 * time.Millisecond)
	return t.cmd.ProcessState.ExitCode()
}

// pair plays two people. Each round it compares the two fingerprints as read
// off the screens and presses the same key on both. In a realign round it
// reads every window fingerprint on each side and picks the closest pair that
// matches, which is what two people talking would converge on.
func pair(bin, fileA, fileB string, w, h int, out string) {
	write := writer(out)
	a := start("A", bin, fileA, w, h)
	b := start("B", bin, fileB, w, h)

	var transcript strings.Builder
	sa, sb := settle(a, b, 1)
	write("step1-A.txt", sa.raw)
	write("step1-B.txt", sb.raw)
	blockColours(a, &transcript)
	blockColours(b, &transcript)

	for sa.kind != "done" {
		if sa.kind != sb.kind || sa.step != sb.step {
			fail("screens disagree:\nA:\n%s\nB:\n%s", sa.raw, sb.raw)
		}
		step := sa.step
		if sa.kind == "realign" {
			fa, fb := windows(a), windows(b)
			bi, bj := -1, -1
			for i, x := range fa {
				for j, y := range fb {
					if x == y && (bi < 0 || i+j < bi+bj) {
						bi, bj = i, j
					}
				}
			}
			if bi < 0 {
				fail("step %d: no cursor pair makes the screens match", step)
			}
			sa, sb = moveTo(a, bi), moveTo(b, bj)
			if sa.fingerprint != sb.fingerprint {
				fail("realigned screens differ: %s vs %s", sa.fingerprint, sb.fingerprint)
			}
			fmt.Fprintf(&transcript, "step %2d  realign  A moves %d, B moves %d, both read %q -> s\n", step, bi, bj, sa.fingerprint)
			write(fmt.Sprintf("realign-step%d-A.txt", step), sa.raw)
			write(fmt.Sprintf("realign-step%d-B.txt", step), sb.raw)
			both(a, b, "s")
		} else {
			key := "d"
			if sa.fingerprint == sb.fingerprint {
				key = "s"
			}
			fmt.Fprintf(&transcript, "step %2d  %-7s  A %-32q B %-32q -> %s\n", step, sa.kind, sa.fingerprint, sb.fingerprint, key)
			both(a, b, key)
		}
		sa, sb = settle(a, b, step+1)
	}
	if sb.kind != "done" {
		fail("A is done, B is not:\n%s", sb.raw)
	}

	write("done-A.txt", a.screen())
	write("done-B.txt", b.screen())
	both(a, b, "q")
	codeA, codeB := waitExit(a), waitExit(b)
	fmt.Fprintf(&transcript, "exit codes: A %d, B %d\n", codeA, codeB)
	write("after-quit-A.txt", a.screen())
	write("after-quit-B.txt", b.screen())
	write("transcript.txt", transcript.String())
	fmt.Printf("done at step %d, %d keys on A, %d keys on B, exit codes %d and %d\n", sa.step, a.keys, b.keys, codeA, codeB)
	fmt.Printf("evidence: %s\n", out)
}

var named = map[string]string{
	"up": "\x1b[A", "down": "\x1b[B", "pgup": "\x1b[5~", "pgdn": "\x1b[6~",
	"home": "\x1b[H", "end": "\x1b[F", "ctrl+c": "\x03", "enter": "\r", "esc": "\x1b",
}

// keys drives one instance with a fixed key list and saves the screen after
// every key. Use it for behaviour that needs no partner: undo, help, cursor
// limits, quitting, resize-independent layout at a given size.
func keys(bin, file string, w, h int, out string, list []string) {
	write := writer(out)
	t := start("solo", bin, file, w, h)
	var transcript strings.Builder
	record := func(i int, label string) {
		raw := t.quiet()
		s := parse(raw)
		name := fmt.Sprintf("%02d-%s.txt", i, strings.NewReplacer("+", "", "?", "help", "/", "").Replace(label))
		write(name, raw)
		line := fmt.Sprintf("%-14s step %-3d %-8s %s", name, s.step, s.kind, s.fingerprint)
		if s.cursor == endOfFile {
			line += "  cursor at end of file"
		} else if s.cursor >= 0 {
			line += fmt.Sprintf("  cursor at line %d", s.cursor)
		}
		fmt.Println(line)
		fmt.Fprintln(&transcript, line)
	}
	record(0, "start")
	for i, k := range list {
		if t.exited() {
			fail("gapdiff exited before key %q", k)
		}
		seq, ok := named[k]
		if !ok {
			seq = k
		}
		t.press(seq)
		if t.exited() {
			break
		}
		record(i+1, k)
	}
	if !t.exited() {
		t.press("q")
	}
	code := waitExit(t)
	write("after-quit.txt", t.screen())
	fmt.Fprintf(&transcript, "exit code %d\n", code)
	write("transcript.txt", transcript.String())
	fmt.Printf("exit code %d\nevidence: %s\n", code, out)
}

func size(cols, rows string) (int, int) {
	w, err1 := strconv.Atoi(cols)
	h, err2 := strconv.Atoi(rows)
	if err1 != nil || err2 != nil {
		fail("cols and rows must be numbers, got %q and %q", cols, rows)
	}
	return w, h
}

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 7 && args[0] == "pair":
		w, h := size(args[4], args[5])
		pair(args[1], args[2], args[3], w, h, args[6])
	case len(args) >= 6 && args[0] == "keys":
		w, h := size(args[3], args[4])
		keys(args[1], args[2], w, h, args[5], args[6:])
	default:
		fmt.Fprintln(os.Stderr, "usage: harness pair <gapdiff> <fileA> <fileB> <cols> <rows> <outdir>")
		fmt.Fprintln(os.Stderr, "       harness keys <gapdiff> <file> <cols> <rows> <outdir> [key ...]")
		os.Exit(2)
	}
}
