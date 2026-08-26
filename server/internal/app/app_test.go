package app

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestNormalizeBody(t *testing.T) {
	body, err := normalizeBody("  你好\r\nABC  ")
	if err != nil || body != "你好\nABC" {
		t.Fatalf("got %q, %v", body, err)
	}
	if _, err := normalizeBody(strings.Repeat("中", 101)); err == nil {
		t.Fatal("expected length error")
	}
	if _, err := normalizeBody("   "); err == nil {
		t.Fatal("expected empty error")
	}
	if _, err := normalizeBody(string([]byte{0xff})); err == nil || utf8.ValidString(string([]byte{0xff})) {
		t.Fatal("expected utf8 error")
	}
}

func TestCaseSensitiveHash(t *testing.T) {
	if contentHash("ABC") == contentHash("abc") {
		t.Fatal("hash must be case-sensitive")
	}
}

func TestRandomID(t *testing.T) {
	a, err := randomID()
	if err != nil || len(a) != 10 {
		t.Fatalf("invalid id %q: %v", a, err)
	}
	b, _ := randomID()
	if a == b {
		t.Fatal("expected unique ids")
	}
}

func TestShanghaiDayRange(t *testing.T) {
	start, end := shanghaiDayRange(time.Date(2026, 8, 6, 8, 0, 0, 0, time.UTC))
	if start != time.Date(2026, 8, 5, 16, 0, 0, 0, time.UTC) || end.Sub(start) != 24*time.Hour {
		t.Fatalf("unexpected Shanghai day range: %s - %s", start, end)
	}
}
