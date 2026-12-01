package main

import (
	"slices"
	"testing"
)

func TestCaseWordsCopied(t *testing.T) {
	words := caseWords{}
	words.add(`Missed dev-3: expected artifact-9. It asked: report totals in SEK at 0.69, as of 2026`)
	original := `const year = 2026;`
	source := `// e.g. { answer: "artifact-9" } in SEK
const year = 2026;`
	got := words.copied(source, original)
	if want := []string{"SEK", "artifact-9"}; !slices.Equal(got, want) {
		t.Fatalf("copied %v, want %v", got, want)
	}
}
