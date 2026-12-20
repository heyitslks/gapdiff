// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// TestMain lets the test binary stand in for the go command. fakeGo copies
// it onto PATH as go and sets NOTICES_FAKE_GO to the directory it answers
// from.
func TestMain(m *testing.M) {
	if dir := os.Getenv("NOTICES_FAKE_GO"); dir != "" {
		os.Exit(answer(dir, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestEveryLicenseFileAtTheModuleRootIsTaken(t *testing.T) {
	module := fstest.MapFS{
		"LICENSE":        {Data: []byte("MIT License\r\n\r\nCopyright (c) 2026 A\r\n\r\n")},
		"licence.md":     {Data: []byte("licence\n")},
		"COPYING":        {Data: []byte("copying")},
		"NOTICE.txt":     {Data: []byte("notice\n")},
		"PATENTS":        {Data: []byte("patents\n")},
		"README.md":      {Data: []byte("readme\n")},
		"sub/LICENSE":    {Data: []byte("vendored\n")},
		"LICENSES/MIT":   {Data: []byte("in a directory\n")},
		"LICENSE-APACHE": {Data: []byte("apache\n")},
	}
	got, err := licenseFiles(module, "example.com/a", "v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	want := []notice{
		{"example.com/a", "v1.2.3", "COPYING", "copying\n"},
		{"example.com/a", "v1.2.3", "LICENSE", "MIT License\n\nCopyright (c) 2026 A\n"},
		{"example.com/a", "v1.2.3", "LICENSE-APACHE", "apache\n"},
		{"example.com/a", "v1.2.3", "NOTICE.txt", "notice\n"},
		{"example.com/a", "v1.2.3", "licence.md", "licence\n"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestAModuleWithoutALicenseIsAnError(t *testing.T) {
	module := fstest.MapFS{"README.md": {Data: []byte("MIT\n")}, "sub/LICENSE": {Data: []byte("MIT\n")}}
	_, err := licenseFiles(module, "example.com/unlicensed", "v0.1.0")
	if err == nil || !strings.Contains(err.Error(), "example.com/unlicensed v0.1.0 has no LICENSE") {
		t.Errorf("err = %v, want it to name example.com/unlicensed v0.1.0", err)
	}
}

func TestTheFileHasTheHeaderThenOneSectionPerLicense(t *testing.T) {
	got := string(render([]notice{
		{goName, "go1.27.5", "LICENSE", "Copyright 2009 The Go Authors.\n"},
		{"example.com/a", "v1.2.3", "LICENSE", "MIT License\n"},
	}))
	rule := strings.Repeat("-", 80)
	want := header + `
` + rule + `
Go standard library and runtime go1.27.5, LICENSE
` + rule + `

Copyright 2009 The Go Authors.

` + rule + `
example.com/a v1.2.3, LICENSE
` + rule + `

MIT License
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCheckNamesTheFirstLineThatDiffers(t *testing.T) {
	want := []byte("head\n\nexample.com/a v1.2.4, LICENSE\nMIT\n")
	if err := compare(want, want); err != nil {
		t.Errorf("the same bytes: %v", err)
	}
	err := compare([]byte("head\n\nexample.com/a v1.2.3, LICENSE\nMIT\n"), want)
	if err == nil {
		t.Fatal("a stale version passed the check")
	}
	for _, part := range []string{
		"THIRD_PARTY_NOTICES is out of date at line 3",
		`"example.com/a v1.2.3, LICENSE"`, `"example.com/a v1.2.4, LICENSE"`,
		"Run go run ./scripts/notices",
	} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("err = %q, want it to contain %q", err, part)
		}
	}
	if err := compare(want[:len(want)-4], want); err == nil || !strings.Contains(err.Error(), "the end of the file") {
		t.Errorf("a truncated file: err = %v, want it to say the file ends early", err)
	}
}

// The notices must cover every binary that scripts/release.sh builds.
func TestTheTargetsAreTheOnesReleaseShBuilds(t *testing.T) {
	script, err := os.ReadFile("../release.sh")
	if err != nil {
		t.Fatal(err)
	}
	loop := regexp.MustCompile(`(?m)^for target in (.+); do$`).FindSubmatch(script)
	if loop == nil {
		t.Fatal("no `for target in ...; do` line in scripts/release.sh")
	}
	if got := strings.Fields(string(loop[1])); !slices.Equal(got, targets) {
		t.Errorf("release.sh builds %v, notices lists %v", got, targets)
	}
}

func TestUsage(t *testing.T) {
	tests := []struct {
		args   []string
		code   int
		stderr string
	}{
		{[]string{"-h"}, 0, "-check"},
		{[]string{"-x"}, 2, "flag provided but not defined: -x"},
		{[]string{"extra"}, 2, "usage: go run ./scripts/notices [-check]"},
	}
	for _, tt := range tests {
		var stderr bytes.Buffer
		if code := run(tt.args, &stderr); code != tt.code || !strings.Contains(stderr.String(), tt.stderr) {
			t.Errorf("%v: exit code %d, stderr %q, want %d and %q", tt.args, code, stderr.String(), tt.code, tt.stderr)
		}
	}
}

func TestTheGoVersionComesFromGoMod(t *testing.T) {
	t.Chdir(t.TempDir())
	var stderr bytes.Buffer
	if code := run(nil, &stderr); code != 1 || !strings.Contains(stderr.String(), "run this from the repository root") {
		t.Errorf("without go.mod: exit code %d, stderr %q, want 1 and a hint to run from the root", code, stderr.String())
	}
	writeFile(t, ".", "go.mod", "module example.com/a\n")
	stderr.Reset()
	if code := run(nil, &stderr); code != 1 || stderr.String() != "notices: go.mod has no go line\n" {
		t.Errorf("without a go line: exit code %d, stderr %q, want 1 and no go line", code, stderr.String())
	}
}

// collect asks go list for every release target, with the settings of
// scripts/build.sh and the toolchain go.mod names, and takes each linked
// module's license once, after the standard library's.
func TestCollectTakesTheLicensesOfEveryModuleLinkedForAnyTarget(t *testing.T) {
	m := newModules(t)
	both := goList(m.module("example.com/b", "v1.0.0", "LICENSE"), stdPackage, mainPackage)
	windows := goList(m.module("example.com/a", "v0.2.0", "COPYING"), m.replaced("example.com/old", "example.com/new", "v2.0.0", "LICENSE.md"), both)
	answers := m.answers()
	for _, target := range targets {
		answers["list -deps -json=Module . for "+target] = reply{Stdout: both}
		if strings.HasPrefix(target, "windows/") {
			answers["list -deps -json=Module . for "+target] = reply{Stdout: windows}
		}
	}
	calls := fakeGo(t, answers)

	got, err := collect("1.27.5")
	if err != nil {
		t.Fatal(err)
	}
	want := []notice{
		{goName, "go1.27.5", "LICENSE", "Copyright 2009 The Go Authors.\n"},
		{"example.com/a", "v0.2.0", "COPYING", "example.com/a v0.2.0\n"},
		{"example.com/b", "v1.0.0", "LICENSE", "example.com/b v1.0.0\n"},
		{"example.com/new", "v2.0.0", "LICENSE.md", "example.com/new v2.0.0\n"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	settings := " with GOTOOLCHAIN=go1.27.5 CGO_ENABLED=0 GOFLAGS= GOWORK=off GOEXPERIMENT="
	wantCalls := []string{
		"env GOHOSTOS GOHOSTARCH" + settings,
		"mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64" + settings,
	}
	for _, target := range targets {
		wantCalls = append(wantCalls, "list -deps -json=Module . for "+target+settings)
	}
	if got := calls(); !slices.Equal(got, wantCalls) {
		t.Errorf("go ran as\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantCalls, "\n"))
	}
}

func TestWritesTheNoticesThatCheckThenAccepts(t *testing.T) {
	m := newModules(t)
	answers := m.answers()
	for _, target := range targets {
		answers["list -deps -json=Module . for "+target] = reply{Stdout: goList(m.module("example.com/b", "v1.0.0", "LICENSE"))}
	}
	fakeGo(t, answers)
	t.Chdir(t.TempDir())
	writeFile(t, ".", "go.mod", "module github.com/heyitslks/gapdiff\n\ngo 1.27.5\n")

	var stderr bytes.Buffer
	if code := run([]string{"-check"}, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "notices: open THIRD_PARTY_NOTICES") {
		t.Errorf("-check without the file: exit code %d, stderr %q, want 1 and the missing file", code, stderr.String())
	}
	stderr.Reset()
	if code := run(nil, &stderr); code != 0 || stderr.Len() > 0 {
		t.Fatalf("exit code %d, stderr %q, want 0 and nothing", code, stderr.String())
	}
	written := string(readFile(t, ".", "THIRD_PARTY_NOTICES"))
	std := strings.Index(written, "Go standard library and runtime go1.27.5, LICENSE\n")
	b := strings.Index(written, "example.com/b v1.0.0, LICENSE\n")
	if !strings.HasPrefix(written, header) || std < 0 || b < std {
		t.Errorf("THIRD_PARTY_NOTICES lacks the header, then the standard library, then example.com/b:\n%s", written)
	}
	if code := run([]string{"-check"}, &stderr); code != 0 || stderr.Len() > 0 {
		t.Errorf("-check after writing: exit code %d, stderr %q, want 0 and nothing", code, stderr.String())
	}

	writeFile(t, ".", "THIRD_PARTY_NOTICES", strings.Replace(written, "v1.0.0", "v0.9.0", 1))
	if code := run([]string{"-check"}, &stderr); code != 1 || !strings.Contains(stderr.String(), "THIRD_PARTY_NOTICES is out of date at line") {
		t.Errorf("-check on a stale file: exit code %d, stderr %q, want 1 and out of date", code, stderr.String())
	}

	if err := os.Remove("THIRD_PARTY_NOTICES"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("THIRD_PARTY_NOTICES", 0o750); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := run(nil, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "notices: open THIRD_PARTY_NOTICES") {
		t.Errorf("a directory in the way: exit code %d, stderr %q, want 1 and the file it could not write", code, stderr.String())
	}
}

func TestCollectFailsAndSaysWhy(t *testing.T) {
	m := newModules(t)
	unlicensed := filepath.Join(t.TempDir(), "unlicensed")
	if err := os.Mkdir(unlicensed, 0o750); err != nil {
		t.Fatal(err)
	}
	listing := func(packages ...string) map[string]reply {
		answers := m.answers()
		for _, target := range targets {
			answers["list -deps -json=Module . for "+target] = reply{Stdout: goList(packages...)}
		}
		return answers
	}
	tests := []struct {
		name    string
		answers map[string]reply
		want    string
	}{
		{
			"a failed go command",
			map[string]reply{"env GOHOSTOS GOHOSTARCH": {Stderr: "go: cannot find GOROOT\n", Code: 2}},
			"go env GOHOSTOS GOHOSTARCH: exit status 2\ngo: cannot find GOROOT\n",
		},
		{
			"a failed download",
			mergeReplies(m.answers(), map[string]reply{
				"mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64": {Stderr: "dial tcp: lookup proxy.golang.org: no such host\n", Code: 1},
			}),
			"go mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64: exit status 1\ndial tcp: lookup proxy.golang.org: no such host\n",
		},
		{
			"a download that prints no JSON",
			mergeReplies(m.answers(), map[string]reply{
				"mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64": {Stdout: "Dir: /x\n"},
			}),
			"go mod download golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64: invalid character",
		},
		{
			"a toolchain that is not there",
			mergeReplies(m.answers(), map[string]reply{
				"mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64": {Stdout: toolchainAt(filepath.Join(unlicensed, "missing"))},
			}),
			goName + " go1.27.5: open .:",
		},
		{
			"a toolchain without a license",
			mergeReplies(m.answers(), map[string]reply{
				"mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64": {Stdout: toolchainAt(unlicensed)},
			}),
			goName + " go1.27.5 has no LICENSE",
		},
		{
			"a failed go list",
			mergeReplies(listing(), map[string]reply{"list -deps -json=Module . for darwin/arm64": {Stderr: "go: updates to go.mod needed\n", Code: 1}}),
			"go list -deps -json=Module .: exit status 1\ngo: updates to go.mod needed\n",
		},
		{
			"a go list that prints no JSON",
			mergeReplies(listing(), map[string]reply{"list -deps -json=Module . for linux/arm64": {Stdout: "{"}}),
			"go list for linux/arm64: unexpected EOF",
		},
		{
			"a module that is not downloaded",
			listing(`{"Module": {"Path": "example.com/c", "Version": "v1.0.0"}}`),
			"example.com/c@v1.0.0 is not in the module cache: run go mod download",
		},
		{
			"a module without a license",
			listing(fmt.Sprintf(`{"Module": {"Path": "example.com/c", "Version": "v1.0.0", "Dir": %q}}`, unlicensed)),
			"example.com/c v1.0.0 has no LICENSE",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeGo(t, tt.answers)
			if _, err := collect("1.27.5"); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// reply is what the fake go command prints and exits with for one command.
type reply struct {
	Stdout, Stderr string
	Code           int
}

// fakeGo puts a go command on PATH that answers each command line from
// answers and fails any other. It returns a function that lists the
// commands it ran, each with the settings collect passed.
func fakeGo(t *testing.T, answers map[string]reply) func() []string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(answers)
	if err != nil {
		t.Fatal(err)
	}
	exe := "go"
	if runtime.GOOS == "windows" {
		exe = "go.exe"
	}
	dir, bin := t.TempDir(), t.TempDir()
	writeFile(t, dir, "answers.json", string(data))
	writeFile(t, dir, "calls", "")
	binary := readFile(t, filepath.Dir(self), filepath.Base(self))
	if err := os.WriteFile(filepath.Join(bin, exe), binary, 0o700); err != nil { //nolint:gosec // G306: the copy runs as the go command, so it must be executable.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("NOTICES_FAKE_GO", dir)
	// Built with -race, the fake would sleep a second before each exit 0 to
	// wait for race reports.
	t.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	return func() []string {
		return strings.Split(strings.TrimSuffix(string(readFile(t, dir, "calls")), "\n"), "\n")
	}
}

// answer is the fake go command. It runs in its own process, so it reports
// a problem on stderr and in its exit code.
func answer(dir string, args []string) int {
	command := strings.Join(args, " ")
	if len(args) > 0 && args[0] == "list" {
		command += " for " + os.Getenv("GOOS") + "/" + os.Getenv("GOARCH")
	}
	var settings strings.Builder
	for _, key := range []string{"GOTOOLCHAIN", "CGO_ENABLED", "GOFLAGS", "GOWORK", "GOEXPERIMENT"} {
		fmt.Fprintf(&settings, " %s=%s", key, os.Getenv(key))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake go:", err)
		return 3
	}
	a, err := lookUp(root, command, settings.String())
	if err = errors.Join(err, root.Close()); err != nil {
		fmt.Fprintln(os.Stderr, "fake go:", err)
		return 3
	}
	_, _ = os.Stdout.WriteString(a.Stdout)
	_, _ = os.Stderr.WriteString(a.Stderr)
	return a.Code
}

// lookUp appends command with its settings to the calls file in root, and
// returns its reply from answers.json there.
func lookUp(root *os.Root, command, settings string) (reply, error) {
	var answers map[string]reply
	data, err := root.ReadFile("answers.json")
	if err == nil {
		err = json.Unmarshal(data, &answers)
	}
	if err != nil {
		return reply{}, err
	}
	calls, err := root.OpenFile("calls", os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return reply{}, err
	}
	_, writeErr := fmt.Fprintf(calls, "%s with%s\n", command, settings)
	if err := errors.Join(writeErr, calls.Close()); err != nil {
		return reply{}, err
	}
	a, ok := answers[command]
	if !ok {
		return reply{}, fmt.Errorf("no answer for go %s", command)
	}
	return a, nil
}

// modules makes module directories with license files, and the go command
// output that describes them.
type modules struct {
	t         *testing.T
	toolchain string
}

func newModules(t *testing.T) modules {
	t.Helper()
	toolchain := t.TempDir()
	writeFile(t, toolchain, "LICENSE", "Copyright 2009 The Go Authors.\n")
	writeFile(t, toolchain, "README.md", "The Go Programming Language\n")
	return modules{t, toolchain}
}

// answers are the go env and go mod download replies for a host of
// plan9/amd64, whose toolchain holds the standard library's LICENSE.
func (m modules) answers() map[string]reply {
	return map[string]reply{
		"env GOHOSTOS GOHOSTARCH": {Stdout: "plan9\namd64\n"},
		"mod download -json golang.org/toolchain@v0.0.1-go1.27.5.plan9-amd64": {Stdout: toolchainAt(m.toolchain)},
	}
}

// module returns go list's line for a package of path at version, in a
// module directory that holds one license file, which names them.
func (m modules) module(path, version, license string) string {
	return fmt.Sprintf(`{"Module": {"Path": %q, "Version": %q, "Dir": %q}}`, path, version, m.licensed(path, version, license))
}

// replaced returns go list's line for a package of old, which go.mod
// replaces with path at version.
func (m modules) replaced(old, path, version, license string) string {
	return fmt.Sprintf(`{"Module": {"Path": %q, "Version": "v1.0.0", "Replace": {"Path": %q, "Version": %q, "Dir": %q}}}`,
		old, path, version, m.licensed(path, version, license))
}

func (m modules) licensed(path, version, license string) string {
	m.t.Helper()
	dir := m.t.TempDir()
	writeFile(m.t, dir, license, path+" "+version+"\n")
	return dir
}

// toolchainAt is go mod download's reply for a toolchain in dir.
func toolchainAt(dir string) string {
	return fmt.Sprintf(`{"Path": "golang.org/toolchain", "Dir": %q}`, dir)
}

// Lines of go list -deps -json=Module: a standard library package is in no
// module, and gapdiff's own packages are in the main module.
const (
	stdPackage  = "{}"
	mainPackage = `{"Module": {"Path": "github.com/heyitslks/gapdiff", "Main": true, "Dir": "/src"}}`
)

func goList(packages ...string) string { return strings.Join(packages, "\n") + "\n" }

func mergeReplies(base, over map[string]reply) map[string]reply {
	maps.Copy(base, over)
	return base
}

func readFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(dir), name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
