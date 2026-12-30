package main

import (
	"strings"
	"testing"
	"unicode"
)

func TestGenerateKeepsThePasswordDefault(t *testing.T) {
	output, _, err := runCapturingOutput(t, true, "", "generate")
	if password := strings.TrimSuffix(output, "\n"); err != nil || len(password) != 24 || strings.Contains(password, " ") {
		t.Fatalf("generate = %q, %v", output, err)
	}
	output, _, err = runCapturingOutput(t, true, "", "generate", "-n", "40", "-no-symbols")
	if password := strings.TrimSuffix(output, "\n"); err != nil || len(password) != 40 || strings.ContainsAny(password, "!@#$%^&*-_=+?") {
		t.Fatalf("generate -n 40 -no-symbols = %q, %v", output, err)
	}
}

func TestGeneratePassphrase(t *testing.T) {
	output, _, err := runCapturingOutput(t, true, "", "generate", "--words", "6", "--separator", "space", "--capitalize", "--number")
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Split(strings.TrimSuffix(output, "\n"), " ")
	if len(words) != 6 {
		t.Fatalf("passphrase %q has %d words", output, len(words))
	}
	for _, word := range words {
		if !unicode.IsUpper(rune(word[0])) {
			t.Errorf("%q is not capitalized", word)
		}
	}
	if digitCount := len(strings.Map(func(character rune) rune {
		if unicode.IsDigit(character) {
			return character
		}
		return -1
	}, output)); digitCount != 1 {
		t.Errorf("passphrase %q has %d digits, want 1", output, digitCount)
	}

	output, _, err = runCapturingOutput(t, true, "", "generate", "--capitalize")
	if err != nil || len(strings.Split(strings.TrimSuffix(output, "\n"), "-")) < 5 {
		t.Errorf("--capitalize alone = %q, %v; want five words joined by hyphens", output, err)
	}

	for _, args := range [][]string{
		{"generate", "--words", "2"},
		{"generate", "--words", "21"},
		{"generate", "--separator", "/"},
		{"generate", "--words", "5", "-n", "30"},
		{"generate", "--number", "-no-symbols"},
	} {
		if output, _, err := runCapturingOutput(t, true, "", args...); err == nil {
			t.Errorf("%q accepted: %q", args, output)
		}
	}
}
