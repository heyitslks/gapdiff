// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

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
