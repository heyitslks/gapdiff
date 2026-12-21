// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Command archive packs gapdiff's release binaries into archives and writes
// their SHA256SUMS. scripts/release.sh runs it after building.
//
//	go run ./scripts/archive <version> <bin-dir> <out-dir>
//
// bin-dir holds one directory per target, named <goos>_<goarch>, with the
// binary in it. Every binary must carry version v<version> from a clean
// checkout, or nothing is written.
//
// The same binaries always give the same archive bytes: entries in a fixed
// order, every time set to the commit time, no owner, and no gzip timestamp.
// archive/tar, archive/zip and compress/gzip come from the pinned Go
// toolchain, so the tar or zip on the host cannot change the bytes.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

const module = "github.com/heyitslks/gapdiff"

// docs go into every archive next to the binary. The word list notice and
// the third-party notices are there because the binary contains that code
// and data, and their licenses require the notices to go with every copy.
var docs = []string{"LICENSE", "README.md", "THIRD_PARTY_NOTICES", "internal/fingerprint/bip39_english.NOTICE"}

// target is one platform's archive.
type target struct {
	dir     string // gapdiff_<version>_<goos>_<goarch>, the top directory
	windows bool   // a .zip, not a .tar.gz
	files   []file // sorted by name
}

// file is one entry of an archive.
type file struct {
	name string
	mode fs.FileMode
	data []byte
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) != 3 {
		_, _ = fmt.Fprintln(stderr, "usage: go run ./scripts/archive <version> <bin-dir> <out-dir>")
		return 2
	}
	if err := writeArchives(strings.TrimPrefix(args[0], "v"), args[1], args[2]); err != nil {
		_, _ = fmt.Fprintln(stderr, "archive:", err)
		return 1
	}
	return 0
}

func writeArchives(version, binDir, outDir string) (err error) {
	targets, commit, err := load(version, os.DirFS(binDir), os.DirFS("."))
	if err != nil {
		return err
	}
	out, err := os.OpenRoot(outDir)
	if err != nil {
		return err
	}
	// Close out on every return. Windows cannot remove a directory that
	// is still open.
	defer func() { err = errors.Join(err, out.Close()) }()
	var sums strings.Builder
	for _, t := range targets {
		name, data, err := pack(t, commit)
		if err != nil {
			return err
		}
		if err := out.WriteFile(name, data, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
	}
	return out.WriteFile("SHA256SUMS", []byte(sums.String()), 0o644)
}

// load reads and checks every binary in bins, in name order, and returns
// the targets with the commit time they were built from.
func load(version string, bins, repo fs.FS) ([]target, time.Time, error) {
	dirs, err := fs.ReadDir(bins, ".")
	if err != nil {
		return nil, time.Time{}, err
	}
	var targets []target
	var commit source
	for _, d := range dirs {
		binary, err := binaryOf(bins, d.Name())
		if err != nil {
			return nil, time.Time{}, err
		}
		built, err := check(binary.data, d.Name(), "v"+version)
		if err != nil {
			return nil, time.Time{}, fmt.Errorf("%s/%s: %w", d.Name(), binary.name, err)
		}
		if commit.revision != "" && built.revision != commit.revision {
			return nil, time.Time{}, fmt.Errorf("%s was built from another commit than the others", d.Name())
		}
		commit = built
		files := []file{binary}
		for _, p := range docs {
			data, err := fs.ReadFile(repo, p)
			if err != nil {
				return nil, time.Time{}, err
			}
			files = append(files, file{path.Base(p), 0o644, data})
		}
		slices.SortFunc(files, func(a, b file) int { return strings.Compare(a.name, b.name) })
		targets = append(targets, target{
			dir:     "gapdiff_" + version + "_" + d.Name(),
			windows: strings.HasPrefix(d.Name(), "windows_"),
			files:   files,
		})
	}
	if len(targets) == 0 {
		return nil, time.Time{}, errors.New("no binaries to pack")
	}
	return targets, commit.time, nil
}

// binaryOf reads the binary in the directory of one target.
func binaryOf(bins fs.FS, dir string) (file, error) {
	for _, name := range []string{"gapdiff", "gapdiff.exe"} {
		data, err := fs.ReadFile(bins, dir+"/"+name)
		if err == nil {
			return file{name, 0o755, data}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return file{}, err
		}
	}
	return file{}, fmt.Errorf("no gapdiff binary in %s", dir)
}

// check reads the build information Go embedded in a binary and returns the
// commit time. It fails unless the binary is a release build of version for
// the target <goos>_<goarch>, made from a clean checkout.
func check(binary []byte, target, version string) (source, error) {
	info, err := buildinfo.Read(bytes.NewReader(binary))
	if err != nil {
		return source{}, err
	}
	if info.Main.Path != module {
		return source{}, fmt.Errorf("module is %s, want %s", info.Main.Path, module)
	}
	if info.Main.Version != version {
		return source{}, fmt.Errorf("version is %s, want %s: build from a clean checkout of the tag %s",
			info.Main.Version, version, version)
	}
	goos, goarch, _ := strings.Cut(target, "_")
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	for key, want := range map[string]string{
		"GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0", "-trimpath": "true", "vcs.modified": "false",
	} {
		if settings[key] != want {
			return source{}, fmt.Errorf("built with %s=%q, want %q", key, settings[key], want)
		}
	}
	commit, err := time.Parse(time.RFC3339, settings["vcs.time"])
	if err != nil {
		return source{}, fmt.Errorf("no commit time: %w", err)
	}
	if settings["vcs.revision"] == "" {
		return source{}, errors.New("no commit")
	}
	return source{settings["vcs.revision"], commit}, nil
}

// source is the commit a binary was built from. Two commits can have the
// same time, so the revision tells them apart.
type source struct {
	revision string
	time     time.Time
}

// pack returns the archive's file name and bytes.
func pack(t target, mtime time.Time) (string, []byte, error) {
	var buf bytes.Buffer
	if t.windows {
		err := packZip(&buf, t, mtime)
		return t.dir + ".zip", buf.Bytes(), err
	}
	err := packTarGz(&buf, t, mtime)
	return t.dir + ".tar.gz", buf.Bytes(), err
}

func packTarGz(buf *bytes.Buffer, t target, mtime time.Time) error {
	gz, err := gzip.NewWriterLevel(buf, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	dir := &tar.Header{Name: t.dir + "/", Typeflag: tar.TypeDir, Mode: 0o755, ModTime: mtime, Format: tar.FormatUSTAR}
	if err := tw.WriteHeader(dir); err != nil {
		return err
	}
	for _, f := range t.files {
		h := &tar.Header{
			Name: t.dir + "/" + f.name, Typeflag: tar.TypeReg, Mode: int64(f.mode), Size: int64(len(f.data)),
			ModTime: mtime, Format: tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := tw.Write(f.data); err != nil {
			return err
		}
	}
	return errors.Join(tw.Close(), gz.Close())
}

func packZip(buf *bytes.Buffer, t target, mtime time.Time) error {
	zw := zip.NewWriter(buf)
	dir := &zip.FileHeader{Name: t.dir + "/", Method: zip.Store, Modified: mtime.UTC()}
	dir.SetMode(fs.ModeDir | 0o755)
	if _, err := zw.CreateHeader(dir); err != nil {
		return err
	}
	for _, f := range t.files {
		h := &zip.FileHeader{Name: t.dir + "/" + f.name, Method: zip.Deflate, Modified: mtime.UTC()}
		h.SetMode(f.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := w.Write(f.data); err != nil {
			return err
		}
	}
	return zw.Close()
}
