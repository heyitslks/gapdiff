// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// The size in the header never shows 1000 or more of a unit that has a
// larger one, and a larger file never shows a smaller number of bytes.
// Before the fix, 999,950 to 999,999 bytes showed as "1000.0 kB",
// and a file of 1 GB as "1000.0 MB".
func TestPropertyTheSizeStaysBelowAThousandOfItsUnit(t *testing.T) {
	r := rand.New(rand.NewPCG(15, 16)) //nolint:gosec // G404: a fixed seed repeats the same inputs on every run.
	bytesOf := func(n int) float64 {
		num, unit, _ := strings.Cut(size(n), " ")
		v, err := strconv.ParseFloat(num, 64)
		if err != nil {
			t.Fatalf("size(%d) = %q", n, size(n))
		}
		if unit != "GB" && v >= 1000 {
			t.Fatalf("size(%d) = %q", n, size(n))
		}
		return v * map[string]float64{"byte": 1, "bytes": 1, "kB": 1e3, "MB": 1e6, "GB": 1e9}[unit]
	}
	sizes := []int{0, 1, 999, 1000, 999_949, 999_950, 999_999, 1_000_000, 999_949_999, 999_950_000, 999_999_999, 1_000_000_000}
	for range 100_000 {
		sizes = append(sizes, r.IntN(3_000_000), r.IntN(3_000_000_000))
	}
	for _, n := range sizes {
		if bytesOf(n) > bytesOf(n+1) {
			t.Fatalf("size(%d) = %q is more than size(%d) = %q", n, size(n), n+1, size(n+1))
		}
	}
}
