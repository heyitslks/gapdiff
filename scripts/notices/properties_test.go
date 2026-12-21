// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// randomLicenseText is a license file's text with LF or CRLF line ends and
// up to two newlines at the end, and what the notice must hold of it: the
// same lines with LF ends and one final newline.
func randomLicenseText(rng *rand.Rand) (raw, want string) {
	var lines []string
	for range 1 + rng.IntN(4) {
		lines = append(lines, []string{"MIT License", "", "Copyright (c) 2026 A", "Permission is hereby granted"}[rng.IntN(4)])
	}
	lines = append(lines, "end "+strconv.Itoa(rng.IntN(1000)))
	end := []string{"\n", "\r\n"}[rng.IntN(2)]
	return strings.Join(lines, end) + strings.Repeat(end, rng.IntN(3)), strings.Join(lines, "\n") + "\n"
}

// Property, guarding 943a274 (#7), where the binary and the archives
// shipped without the third-party license notices: for any module root,
// licenseFiles takes every regular file at the root whose name starts with
// LICENSE, LICENCE, COPYING or NOTICE in any case, in name order and with
// its whole text, takes no other file, and fails only when there is none.
func TestPropertyEveryLicenseFileOfAModuleIsTaken(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 0x943a274)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	licenses := []string{"LICENSE", "License", "license", "LICENCE", "Licence", "COPYING", "copying", "NOTICE", "Notice"}
	others := []string{"README", "PATENTS", "UNLICENSE", "COPYRIGHT", "AUTHORS", "go.mod"}
	suffixes := []string{"", ".md", ".txt", "-MIT", "_APACHE", "S"}
	for c := range 500 {
		root := fstest.MapFS{}
		want := map[string]string{}
		for range rng.IntN(7) {
			isLicense := rng.IntN(2) == 0
			name := others[rng.IntN(len(others))]
			if isLicense {
				name = licenses[rng.IntN(len(licenses))]
			}
			name += suffixes[rng.IntN(len(suffixes))]
			raw, text := randomLicenseText(rng)
			switch rng.IntN(5) {
			case 0:
				// In a directory below the root.
				root["sub/"+name] = &fstest.MapFile{Data: []byte(raw)}
			case 1:
				// A directory with a license file's name.
				if _, isFile := root[name]; isFile {
					continue
				}
				root[name+"/MIT"] = &fstest.MapFile{Data: []byte(raw)}
				delete(want, name)
			default:
				if _, isDir := root[name+"/MIT"]; isDir {
					continue
				}
				root[name] = &fstest.MapFile{Data: []byte(raw)}
				if isLicense {
					want[name] = text
				}
			}
		}
		got, err := licenseFiles(root, "example.com/m", "v1.0.0")
		if len(want) == 0 {
			if err == nil {
				t.Fatalf("case %d: a module root of %v without a license file gave %q, want an error", c, slices.Sorted(maps.Keys(root)), got)
			}
			continue
		}
		var wantNotices []notice
		for _, name := range slices.Sorted(maps.Keys(want)) {
			wantNotices = append(wantNotices, notice{"example.com/m", "v1.0.0", name, want[name]})
		}
		if err != nil || !slices.Equal(got, wantNotices) {
			t.Fatalf("case %d: a module root of %v gave %q, %v\nwant %q", c, slices.Sorted(maps.Keys(root)), got, err, wantNotices)
		}
	}
}

// Property, guarding 943a274 (#7), whose check mode keeps the committed
// THIRD_PARTY_NOTICES in step with the modules: for any notices, the
// rendered file holds each notice under a heading that names its module,
// version and file, in order, and compare accepts that file and rejects it
// after any one line is changed, dropped or added.
func TestPropertyTheCheckRejectsAnyStaleNotices(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 0xc0e)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	for c := range 300 {
		var notices []notice
		for i := range rng.IntN(5) {
			_, text := randomLicenseText(rng)
			notices = append(notices, notice{fmt.Sprintf("example.com/m%d", i), "v1." + strconv.Itoa(rng.IntN(9)) + ".0", "LICENSE", text})
		}
		want := render(notices)
		rest := string(want)
		for _, n := range notices {
			_, after, found := strings.Cut(rest, n.name+" "+n.version+", "+n.file+"\n")
			if !found {
				t.Fatalf("case %d: the file lacks the heading of %s %s after the notices before it", c, n.name, n.version)
			}
			if !strings.Contains(after, n.text) {
				t.Fatalf("case %d: the text of %s %s is not whole under its heading", c, n.name, n.version)
			}
			rest = after
		}
		if err := compare(want, want); err != nil {
			t.Fatalf("case %d: compare rejects the file it would write: %v", c, err)
		}

		lines := slices.Collect(strings.Lines(string(want)))
		at := rng.IntN(len(lines))
		stale := slices.Clone(lines)
		switch rng.IntN(3) {
		case 0:
			stale[at] = "v0.0.0 " + stale[at]
		case 1:
			stale = slices.Delete(stale, at, at+1)
		case 2:
			stale = slices.Insert(stale, at, "an extra line\n")
		}
		if err := compare([]byte(strings.Join(stale, "")), want); err == nil {
			t.Fatalf("case %d: compare accepts the file with line %d changed", c, at+1)
		}
	}
}

// Property, guarding 943a274 (#7): for any modules, each linked on any
// subset of the release targets and any of them replaced, collect returns
// the standard library's license first, then one notice for each module
// linked on at least one target, under the path and version that go.mod
// replaces it with, in path order.
func TestPropertyCollectTakesEveryModuleLinkedOnAnyTarget(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 0x11c)) //nolint:gosec // G404: a fixed seed makes the cases repeatable, and nothing here is secret.
	for c := range 4 {
		t.Run(strconv.Itoa(c), func(t *testing.T) {
			m := newModules(t)
			answers := m.answers()
			listed, linked := map[string][]string{}, map[string][]string{}
			want := map[string]notice{}
			for i := range 1 + rng.IntN(6) {
				path, version := fmt.Sprintf("example.com/m%d", i), fmt.Sprintf("v%d.0.0", 1+rng.IntN(3))
				line := m.module(path, version, "LICENSE")
				final := notice{path, version, "LICENSE", path + " " + version + "\n"}
				if rng.IntN(3) == 0 {
					final.name = fmt.Sprintf("example.com/fork%d", i)
					line = m.replaced(path, final.name, version, "LICENSE")
					final.text = final.name + " " + version + "\n"
				}
				for _, target := range targets {
					if rng.IntN(3) == 0 {
						listed[target] = append(listed[target], line)
						linked[target] = append(linked[target], path)
						want[final.name] = final
					}
				}
			}
			for _, target := range targets {
				answers["list -deps -json=Module . for "+target] = reply{Stdout: goList(append(listed[target], stdPackage, mainPackage)...)}
			}
			fakeGo(t, answers)

			got, err := collect("1.27.5")
			if err != nil {
				t.Fatal(err)
			}
			wantNotices := []notice{{goName, "go1.27.5", "LICENSE", "Copyright 2009 The Go Authors.\n"}}
			for _, name := range slices.Sorted(maps.Keys(want)) {
				wantNotices = append(wantNotices, want[name])
			}
			if !slices.Equal(got, wantNotices) {
				t.Errorf("modules linked per target %q:\ngot  %q\nwant %q", linked, got, wantNotices)
			}
		})
	}
}
