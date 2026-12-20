// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Command notices writes THIRD_PARTY_NOTICES: the license files of the Go
// standard library and of every module linked into gapdiff's release
// binaries. Run it from the repository root after a dependency changes, and
// commit the result.
//
//	go run ./scripts/notices          # write THIRD_PARTY_NOTICES
//	go run ./scripts/notices -check   # fail if it is out of date
//
// The modules are those that go list -deps finds for the main package on
// each release target, with the settings of scripts/build.sh, so test and
// harness dependencies are left out. Each module's license files come from
// the module cache at the exact version: every file at the module root
// whose name starts with LICENSE, LICENCE, COPYING or NOTICE, in any case.
// A linked module without one is an error. The output has no times and no
// paths of this machine, so the same go.mod and go.sum always give the same
// bytes.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const out = "THIRD_PARTY_NOTICES"

// targets are the platforms scripts/release.sh builds, as GOOS/GOARCH.
var targets = []string{
	"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64",
}

// notice is one license file of one part of the binary.
type notice struct {
	name    string // the module path, or goName for the standard library
	version string // the module version, or the Go version, go1.27.5
	file    string // the file name, such as LICENSE or COPYING.md
	text    string // LF line endings, ending in one newline
}

const goName = "Go standard library and runtime"

const header = `Third-party notices for gapdiff

gapdiff's binary contains the Go standard library and runtime and the Go
modules below. Their licenses require that their copyright notices and
license texts go with every copy. Each section below is one license file
of one module, at the version that gapdiff is built with.

This file is generated. After a dependency changes, run

    go run ./scripts/notices

and commit the result.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	check := flags.Bool("check", false, "fail if "+out+" differs from what this would write")
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return 2
	case flags.NArg() != 0:
		_, _ = fmt.Fprintln(stderr, "usage: go run ./scripts/notices [-check]")
		return 2
	}
	if err := generate(*check); err != nil {
		_, _ = fmt.Fprintln(stderr, "notices:", err)
		return 1
	}
	return 0
}

func generate(check bool) error {
	goVersion, err := goLine("go.mod")
	if err != nil {
		return err
	}
	notices, err := collect(goVersion)
	if err != nil {
		return err
	}
	want := render(notices)
	if !check {
		return os.WriteFile(out, want, 0o644) //nolint:gosec // G306: a file committed to the repository, read by anyone.
	}
	have, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	return compare(have, want)
}

// goLine returns the Go version that go.mod's go line names, such as 1.27.5.
func goLine(gomod string) (string, error) {
	data, err := os.ReadFile(gomod) //nolint:gosec // G304: a fixed name, read from the repository root.
	if err != nil {
		return "", fmt.Errorf("%w: run this from the repository root", err)
	}
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "go "); ok {
			return v, nil
		}
	}
	return "", errors.New("go.mod has no go line")
}

// module is the part of go list's JSON that names a package's module.
type module struct {
	Path    string
	Version string
	Dir     string
	Main    bool
	Replace *module
}

// collect returns the notices for everything linked into the release
// binaries: the standard library first, then each module in path order.
func collect(goVersion string) ([]notice, error) {
	// The settings of scripts/build.sh, and the toolchain that go.mod
	// names, as scripts/release.sh uses.
	env := append(os.Environ(),
		"GOTOOLCHAIN=go"+goVersion, "CGO_ENABLED=0", "GOFLAGS=", "GOWORK=off", "GOEXPERIMENT=")

	// The standard library's license comes from the official toolchain of
	// that version, which the go command downloads to switch toolchains.
	// The GOROOT of a packaged Go, such as Homebrew's, may not hold it.
	host, err := goCmd(env, "env", "GOHOSTOS", "GOHOSTARCH")
	if err != nil {
		return nil, err
	}
	hostOS, hostArch, _ := strings.Cut(strings.TrimSpace(string(host)), "\n")
	toolchain, err := download(env, "golang.org/toolchain@v0.0.1-go"+goVersion+"."+hostOS+"-"+hostArch)
	if err != nil {
		return nil, err
	}
	std, err := licenseFiles(os.DirFS(toolchain), goName, "go"+goVersion)
	if err != nil {
		return nil, err
	}

	modules := map[string]module{}
	for _, target := range targets {
		goos, goarch, _ := strings.Cut(target, "/")
		list, err := goCmd(append(env, "GOOS="+goos, "GOARCH="+goarch), "list", "-deps", "-json=Module", ".")
		if err != nil {
			return nil, err
		}
		for dec := json.NewDecoder(bytes.NewReader(list)); ; {
			var pkg struct{ Module *module }
			err := dec.Decode(&pkg)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("go list for %s: %w", target, err)
			}
			if m := pkg.Module; m != nil && !m.Main {
				if m.Replace != nil {
					m = m.Replace
				}
				modules[m.Path] = *m
			}
		}
	}

	notices := std
	for _, p := range slices.Sorted(maps.Keys(modules)) {
		m := modules[p]
		if m.Dir == "" {
			return nil, fmt.Errorf("%s@%s is not in the module cache: run go mod download", m.Path, m.Version)
		}
		found, err := licenseFiles(os.DirFS(m.Dir), m.Path, m.Version)
		if err != nil {
			return nil, err
		}
		notices = append(notices, found...)
	}
	return notices, nil
}

// licenseFiles reads the license files at the root of one module, in name
// order, and fails if there are none.
func licenseFiles(root fs.FS, name, version string) ([]notice, error) {
	entries, err := fs.ReadDir(root, ".")
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, version, err)
	}
	var found []notice
	for _, e := range entries {
		if !e.Type().IsRegular() || !isLicense(e.Name()) {
			continue
		}
		data, err := fs.ReadFile(root, e.Name())
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", name, version, err)
		}
		text := strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") + "\n"
		found = append(found, notice{name, version, e.Name(), text})
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("%s %s has no LICENSE, LICENCE, COPYING or NOTICE file at its root, "+
			"so gapdiff cannot ship its license: find its license before linking it", name, version)
	}
	return found, nil
}

func isLicense(file string) bool {
	upper := strings.ToUpper(file)
	for _, prefix := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

// render writes the header, then one section per notice.
func render(notices []notice) []byte {
	var b strings.Builder
	b.WriteString(header)
	rule := strings.Repeat("-", 80) + "\n"
	for _, n := range notices {
		fmt.Fprintf(&b, "\n%s%s %s, %s\n%s\n%s", rule, n.name, n.version, n.file, rule, n.text)
	}
	return []byte(b.String())
}

// compare fails unless have is want, and names the first line that differs.
func compare(have, want []byte) error {
	if bytes.Equal(have, want) {
		return nil
	}
	h, w := slices.Collect(strings.Lines(string(have))), slices.Collect(strings.Lines(string(want)))
	i := 0
	for i < len(h) && i < len(w) && h[i] == w[i] {
		i++
	}
	return fmt.Errorf("%s is out of date at line %d: it has %s, but the modules give %s. "+
		"Run go run ./scripts/notices and commit %s", out, i+1, lineAt(h, i), lineAt(w, i), out)
}

func lineAt(lines []string, i int) string {
	if i >= len(lines) {
		return "the end of the file"
	}
	return fmt.Sprintf("%q", strings.TrimSuffix(lines[i], "\n"))
}

// download puts one module version in the module cache and returns its
// directory there.
func download(env []string, moduleVersion string) (string, error) {
	data, err := goCmd(env, "mod", "download", "-json", moduleVersion)
	if err != nil {
		return "", err
	}
	var m module
	if err := json.Unmarshal(data, &m); err != nil {
		return "", fmt.Errorf("go mod download %s: %w", moduleVersion, err)
	}
	return m.Dir, nil
}

func goCmd(env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...) //nolint:gosec,noctx // G204: the arguments are this program's own. A short run with nothing to cancel it.
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, stderr.Bytes())
	}
	return data, nil
}
