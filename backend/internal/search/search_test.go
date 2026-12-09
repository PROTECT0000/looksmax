package search

import "testing"

func TestSnippet(t *testing.T) {
	content := "Lunch on 2026-12-01: nasi goreng 250 g (412 kcal), es teh manis 250 g (90 kcal). Felt bloated afterwards."
	got := Snippet(content, "bloated", 20)
	if got != "…0 g (90 kcal). Felt bloated afterwards." {
		t.Fatalf("snippet %q", got)
	}
	if Snippet("short text", "missing", 50) != "short text" {
		t.Fatal("no match returns the start")
	}
}
