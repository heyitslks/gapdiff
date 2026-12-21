// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

// Package fingerprint turns a file, or a range of its lines, into a colour
// and three words that two people can compare by reading them out.
package fingerprint

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"hash"
	"strings"
)

// Colour is one of the 8 fingerprint colours.
type Colour uint8

// The 8 fingerprint colours.
const (
	Red Colour = iota
	Orange
	Yellow
	Green
	Cyan
	Blue
	Purple
	Pink
)

var colours = [8]struct {
	name string
	hex  string
	dark bool
}{
	Red:    {"red", "#E6194B", true},
	Orange: {"orange", "#F58231", false},
	Yellow: {"yellow", "#FFE119", false},
	Green:  {"green", "#3CB44B", false},
	Cyan:   {"cyan", "#42D4F4", false},
	Blue:   {"blue", "#4363D8", true},
	Purple: {"purple", "#911EB4", true},
	Pink:   {"pink", "#F032E6", false},
}

func (c Colour) String() string { return colours[c].name }

// Hex is the colour's fixed RGB value as #RRGGBB.
func (c Colour) Hex() string { return colours[c].hex }

// Dark reports whether white text reads better than black on this colour.
func (c Colour) Dark() bool { return colours[c].dark }

// Fingerprint is what two people compare: one of 8 colours and 3 of 2048
// words, 36 bits of a SHA-256 digest.
type Fingerprint struct {
	Colour Colour
	Words  [3]string
}

func (f Fingerprint) String() string {
	return f.Colour.String() + " " + strings.Join(f.Words[:], " ")
}

//go:embed bip39_english.txt
var wordlist string

var words = strings.Fields(wordlist)

// Bytes fingerprints a whole file byte for byte.
func Bytes(raw []byte) Fingerprint {
	h := start("bytes")
	item(h, raw)
	return finish(h)
}

// Rest fingerprints all lines from an anchor to the end of the file.
func Rest(lines [][]byte) Fingerprint {
	h := start("rest")
	items(h, lines)
	return finish(h)
}

// Prefix fingerprints up to k lines after an anchor. cut says that the file
// ended before k lines.
func Prefix(lines [][]byte, cut bool) Fingerprint {
	h := start("prefix")
	flag(h, cut)
	items(h, lines)
	return finish(h)
}

// Window fingerprints the realign window at a cursor. cut says that the file
// ended inside the window.
func Window(lines [][]byte, cut bool) Fingerprint {
	h := start("window")
	flag(h, cut)
	items(h, lines)
	return finish(h)
}

// hasher gathers what a fingerprint covers in a buffer and hashes it a
// buffer at a time. A fingerprint of lines is two short writes per line, and
// SHA-256 is slow when it gets them one by one.
type hasher struct {
	sum hash.Hash
	buf []byte
}

func start(domain string) *hasher {
	h := &hasher{sum: sha256.New(), buf: make([]byte, 0, 32<<10)}
	item(h, []byte("gapdiff "+domain))
	return h
}

func (h *hasher) flush() {
	h.sum.Write(h.buf)
	h.buf = h.buf[:0]
}

func (h *hasher) write(b []byte) {
	if len(b) > cap(h.buf)-len(h.buf) {
		h.flush()
	}
	if len(b) > cap(h.buf) {
		h.sum.Write(b)
		return
	}
	h.buf = append(h.buf, b...)
}

func flag(h *hasher, b bool) {
	if b {
		h.write([]byte{1})
	} else {
		h.write([]byte{0})
	}
}

func items(h *hasher, lines [][]byte) {
	for _, l := range lines {
		item(h, l)
	}
}

func item(h *hasher, b []byte) {
	if cap(h.buf)-len(h.buf) < 8 {
		h.flush()
	}
	h.buf = binary.BigEndian.AppendUint64(h.buf, uint64(len(b)))
	h.write(b)
}

func finish(h *hasher) Fingerprint {
	h.flush()
	v := binary.BigEndian.Uint64(h.sum.Sum(nil))
	return Fingerprint{
		Colour: Colour(v >> 61),
		Words: [3]string{
			words[v>>50&0x7FF],
			words[v>>39&0x7FF],
			words[v>>28&0x7FF],
		},
	}
}
