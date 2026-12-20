// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
