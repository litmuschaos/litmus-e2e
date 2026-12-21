package utils

import (
	"strings"
	"testing"
)

const allowedChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890-"

func TestGetRandomString(t *testing.T) {
	for _, length := range []int{0, 1, 8, 64, 1000} {
		got := GetRandomString(length)
		if len(got) != length {
			t.Errorf("GetRandomString(%d) has length %d", length, len(got))
		}
		for _, c := range got {
			if !strings.ContainsRune(allowedChars, c) {
				t.Fatalf("GetRandomString(%d) returned the unexpected character %q", length, c)
			}
		}
	}
}

func TestGetRandomStringIsRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		seen[GetRandomString(16)] = true
	}
	if len(seen) < 49 {
		t.Fatalf("expected distinct values, got only %d different strings out of 50", len(seen))
	}
}
