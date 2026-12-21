// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var (
	commit = time.Date(2026, 12, 19, 1, 52, 32, 0, time.UTC)
	sample = target{dir: "gapdiff_0.1.0_linux_amd64", files: []file{
		{"LICENSE", 0o644, []byte("license\n")},
		{"gapdiff", 0o755, []byte("binary")},
	}}
)

func TestTarGzHoldsTheFilesWithFixedTimesAndNoOwner(t *testing.T) {
	name, data := packed(t, sample)
	if name != "gapdiff_0.1.0_linux_amd64.tar.gz" {
		t.Errorf("name = %s", name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !gz.ModTime.IsZero() || gz.Name != "" {
		t.Errorf("gzip header has time %v and name %q, want neither", gz.ModTime, gz.Name)
	}
	var got []string
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !h.ModTime.Equal(commit) || h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" {
			t.Errorf("%s: time %v, owner %d:%d %q:%q", h.Name, h.ModTime, h.Uid, h.Gid, h.Uname, h.Gname)
		}
		got = append(got, h.Name+" "+h.FileInfo().Mode().String())
	}
	want := "gapdiff_0.1.0_linux_amd64/ drwxr-xr-x, gapdiff_0.1.0_linux_amd64/LICENSE -rw-r--r--, gapdiff_0.1.0_linux_amd64/gapdiff -rwxr-xr-x"
	if strings.Join(got, ", ") != want {
		t.Errorf("entries:\n got %s\nwant %s", strings.Join(got, ", "), want)
	}
}

func TestZipHoldsTheFilesWithFixedTimes(t *testing.T) {
	windows := sample
	windows.dir, windows.windows = "gapdiff_0.1.0_windows_amd64", true
	name, data := packed(t, windows)
	if name != "gapdiff_0.1.0_windows_amd64.zip" {
		t.Errorf("name = %s", name)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range zr.File {
		if !f.Modified.Equal(commit) {
			t.Errorf("%s: time %v, want %v", f.Name, f.Modified, commit)
		}
		got = append(got, f.Name+" "+f.Mode().String())
	}
	want := "gapdiff_0.1.0_windows_amd64/ drwxr-xr-x, gapdiff_0.1.0_windows_amd64/LICENSE -rw-r--r--, gapdiff_0.1.0_windows_amd64/gapdiff -rwxr-xr-x"
	if strings.Join(got, ", ") != want {
		t.Errorf("entries:\n got %s\nwant %s", strings.Join(got, ", "), want)
	}
}

func TestCheckRefusesABinaryThatIsNotTheRelease(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := fs.ReadFile(os.DirFS(filepath.Dir(self)), filepath.Base(self))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := check(binary, "linux_amd64", "v0.1.0"); err == nil {
		t.Error("check accepted a test binary as release v0.1.0")
	}
	if _, err := check([]byte("not a binary"), "linux_amd64", "v0.1.0"); err == nil {
		t.Error("check accepted bytes that are not a Go binary")
	}
}

// packed packs t twice and fails unless both archives are the same bytes.
func packed(t *testing.T, tg target) (string, []byte) {
	t.Helper()
	name, first, err := pack(tg, commit)
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := pack(tg, commit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("packing the same files twice gave different bytes")
	}
	return name, first
}

func TestUsage(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"v0.1.0", "bin"}, &stderr); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if want := "usage: go run ./scripts/archive <version> <bin-dir> <out-dir>\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestPacksTheReleaseBuildWithTheDocsAndWritesItsSum(t *testing.T) {
	binary := release(t, module, false)
	bins, out := t.TempDir(), t.TempDir()
	target, name := hostTarget(t, bins, binary)
	t.Chdir("../..") // The docs come from the repository root.

	var stderr bytes.Buffer
	if code := run([]string{"v0.1.0", bins, out}, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr.String())
	}
	archive := "gapdiff_0.1.0_" + target + ".tar.gz"
	if runtime.GOOS == "windows" {
		archive = "gapdiff_0.1.0_" + target + ".zip"
	}
	if got := names(t, out); !slices.Equal(got, []string{"SHA256SUMS", archive}) {
		t.Fatalf("%s holds %v, want SHA256SUMS and %s", out, got, archive)
	}
	data := read(t, out, archive)
	if got, want := string(read(t, out, "SHA256SUMS")), fmt.Sprintf("%x  %s\n", sha256.Sum256(data), archive); got != want {
		t.Errorf("SHA256SUMS = %q, want %q", got, want)
	}

	dir := "gapdiff_0.1.0_" + target + "/"
	want := []entry{{dir, nil}}
	for _, doc := range []string{"LICENSE", "README.md", "THIRD_PARTY_NOTICES", "internal/fingerprint/bip39_english.NOTICE"} {
		want = append(want, entry{dir + filepath.Base(doc), read(t, ".", doc)})
	}
	want = append(want, entry{dir + name, binary})
	got := unpack(t, archive, data)
	if !slices.EqualFunc(got, want, func(a, b entry) bool { return a.name == b.name && bytes.Equal(a.data, b.data) }) {
		t.Errorf("archive holds %v, want %v", got, want)
	}
}

func TestWritesNothingWhenABinaryIsNotTheRelease(t *testing.T) {
	bins, out := t.TempDir(), t.TempDir()
	target, name := hostTarget(t, bins, release(t, module, true))
	var stderr bytes.Buffer
	if code := run([]string{"v0.1.0", bins, out}, &stderr); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := "archive: " + target + "/" + name + ": version is v0.1.0+dirty, want v0.1.0: build from a clean checkout of the tag v0.1.0\n"
	if stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
	if got := names(t, out); len(got) > 0 {
		t.Errorf("%s holds %v, want nothing", out, got)
	}
}

// Two commits can have the same commit time. The archives of one release
// must still come from one commit.
func TestWritesNothingWhenTheBinariesComeFromTwoCommitsOfTheSameTime(t *testing.T) {
	bins, out := t.TempDir(), t.TempDir()
	hostTarget(t, bins, release(t, module, false))
	other := "linux_arm64"
	if runtime.GOOS+"_"+runtime.GOARCH == other {
		other = "linux_amd64"
	}
	goos, goarch, _ := strings.Cut(other, "_")
	changed := releaseOf(t, module, "package main\n\nfunc main() { println() }\n", false, goos, goarch)
	if err := os.Mkdir(filepath.Join(bins, other), 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(bins, other), "gapdiff", string(changed))
	t.Chdir("../..")

	var stderr bytes.Buffer
	if code := run([]string{"v0.1.0", bins, out}, &stderr); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "was built from another commit than the others") {
		t.Errorf("stderr = %q", stderr.String())
	}
	if got := names(t, out); len(got) > 0 {
		t.Errorf("%s holds %v, want nothing", out, got)
	}
}

func TestFailsWhenItCannotReadOrWrite(t *testing.T) {
	bins := t.TempDir()
	target, _ := hostTarget(t, bins, release(t, module, false))
	t.Chdir("../..")
	missing := filepath.Join(t.TempDir(), "missing")
	inTheWay := t.TempDir()
	for _, archive := range []string{".tar.gz", ".zip"} {
		if err := os.Mkdir(filepath.Join(inTheWay, "gapdiff_0.1.0_"+target+archive), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for name, args := range map[string][]string{
		"a missing bin-dir":                  {"v0.1.0", missing, t.TempDir()},
		"a missing out-dir":                  {"v0.1.0", bins, missing},
		"a directory where the archive goes": {"v0.1.0", bins, inTheWay},
	} {
		var stderr bytes.Buffer
		if code := run(args, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "archive: ") {
			t.Errorf("%s: exit code %d, stderr %q, want 1 and an archive: error", name, code, stderr.String())
		}
	}
	if got := names(t, inTheWay); slices.Contains(got, "SHA256SUMS") {
		t.Errorf("%s holds SHA256SUMS after the archive failed", inTheWay)
	}
}

func TestLoadRefusesWhatIsNotAReleaseBuild(t *testing.T) {
	clean := release(t, module, false)
	other := release(t, "example.com/gapdiff", false)
	host := runtime.GOOS + "_" + runtime.GOARCH
	repo := fstest.MapFS{}
	for _, doc := range docs {
		repo[doc] = &fstest.MapFile{Data: []byte(doc + "\n")}
	}
	noReadme := fstest.MapFS{}
	for name, f := range repo {
		if name != "README.md" {
			noReadme[name] = f
		}
	}
	tests := []struct {
		name    string
		version string
		bins    fstest.MapFS
		repo    fstest.MapFS
		want    string
	}{
		{"no binaries", "0.1.0", fstest.MapFS{}, repo, "no binaries to pack"},
		{"a target without a binary", "0.1.0", fstest.MapFS{"linux_amd64/README": {}}, repo, "no gapdiff binary in linux_amd64"},
		{"a directory named gapdiff", "0.1.0", fstest.MapFS{"linux_amd64/gapdiff/x": {}}, repo, "linux_amd64/gapdiff"},
		{"another version", "0.2.0", binIn(host, clean), repo, "version is v0.1.0, want v0.2.0"},
		{"another module", "0.1.0", binIn(host, other), repo, "module is example.com/gapdiff, want " + module},
		{
			"another target", "0.1.0", binIn(runtime.GOOS+"_otherarch", clean), repo,
			fmt.Sprintf("built with GOARCH=%q, want %q", runtime.GOARCH, "otherarch"),
		},
		{"a missing doc", "0.1.0", binIn(host, clean), noReadme, "README.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := load(tt.version, tt.bins, tt.repo); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// release builds a main package of module the way scripts/release.sh builds
// gapdiff: from the tag v0.1.0 on a commit made at commit, with -trimpath
// and CGO_ENABLED=0, for this machine. With dirty, a file changes after the
// commit, so the checkout is not clean.
func release(t *testing.T, module string, dirty bool) []byte {
	t.Helper()
	return releaseOf(t, module, "package main\n\nfunc main() {}\n", dirty, runtime.GOOS, runtime.GOARCH)
}

// releaseOf builds source as the release v0.1.0 for one target, from a
// commit made at the time in commit.
func releaseOf(t *testing.T, module, source string, dirty bool, goos, goarch string) []byte {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("go build takes the version from git, and there is no git: %v", err)
	}
	src, out := t.TempDir(), t.TempDir()
	write(t, src, "go.mod", "module "+module+"\n\ngo 1.24\n")
	write(t, src, "main.go", source)
	write(t, out, "gitconfig", "")
	date := commit.Format(time.RFC3339)
	env := append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+filepath.Join(out, "gitconfig"), "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=gapdiff", "GIT_AUTHOR_EMAIL=gapdiff@example.com", "GIT_AUTHOR_DATE="+date,
		"GIT_COMMITTER_NAME=gapdiff", "GIT_COMMITTER_EMAIL=gapdiff@example.com", "GIT_COMMITTER_DATE="+date,
		"CGO_ENABLED=0", "GOFLAGS=", "GOWORK=off", "GOOS="+goos, "GOARCH="+goarch)
	command := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), args[0], args[1:]...) //nolint:gosec // G204: the git and go command lines below.
		cmd.Dir, cmd.Env = src, env
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, output)
		}
	}
	command("git", "init", "-q")
	command("git", "add", ".")
	command("git", "commit", "-q", "-m", "release")
	command("git", "tag", "v0.1.0")
	if dirty {
		write(t, src, "main.go", "package main\n\nfunc main() { println() }\n")
	}
	command("go", "build", "-trimpath", "-o", filepath.Join(out, "gapdiff"), ".")
	return read(t, out, "gapdiff")
}

// hostTarget puts binary into bins as the release binary for this machine,
// and returns the target and the binary's name.
func hostTarget(t *testing.T, bins string, binary []byte) (target, name string) {
	t.Helper()
	target, name = runtime.GOOS+"_"+runtime.GOARCH, "gapdiff"
	if runtime.GOOS == "windows" {
		name = "gapdiff.exe"
	}
	if err := os.Mkdir(filepath.Join(bins, target), 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(bins, target), name, string(binary))
	return target, name
}

func binIn(target string, binary []byte) fstest.MapFS {
	return fstest.MapFS{target + "/gapdiff": {Data: binary}}
}

type entry struct {
	name string
	data []byte
}

func (e entry) String() string { return fmt.Sprintf("%s (%d bytes)", e.name, len(e.data)) }

// unpack returns the entries of a .tar.gz or .zip in their order, and fails
// unless each has the commit time.
func unpack(t *testing.T, name string, data []byte) []entry {
	t.Helper()
	var entries []entry
	add := func(name string, modified time.Time, r io.Reader) {
		t.Helper()
		if !modified.Equal(commit) {
			t.Errorf("%s: time %v, want %v", name, modified, commit)
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if len(content) == 0 {
			content = nil
		}
		entries = append(entries, entry{name, content})
	}
	if strings.HasSuffix(name, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range zr.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			add(f.Name, f.Modified, r)
		}
		return entries
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return entries
		}
		if err != nil {
			t.Fatal(err)
		}
		add(h.Name, h.ModTime, tr)
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func read(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS(dir), name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
