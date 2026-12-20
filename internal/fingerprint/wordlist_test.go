// Copyright the gapdiff contributors.
// SPDX-License-Identifier: Apache-2.0

package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestWordlistIsTheBIP39EnglishList(t *testing.T) {
	const canonical = "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda"
	sum := sha256.Sum256([]byte(wordlist))
	if got := hex.EncodeToString(sum[:]); got != canonical {
		t.Fatalf("bip39_english.txt sha256 = %s, want %s", got, canonical)
	}
	if len(words) != 2048 {
		t.Fatalf("got %d words, want 2048", len(words))
	}
}
