package item

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unicode"
)

func TestWordlistIsTheEFFLargeList(t *testing.T) {
	// The SHA-256 of https://www.eff.org/files/2016/07/18/eff_large_wordlist.txt, which the file must stay byte for byte.
	if digest := sha256.Sum256([]byte(effLargeWordlist)); hex.EncodeToString(digest[:]) != "addd35536511597a02fa0a9ff1e5284677b8883b83e986e43f15a3db996b903e" {
		t.Errorf("wordlist SHA-256 = %x", digest)
	}
	words := passphraseWords()
	if len(words) != PassphraseWordCount {
		t.Fatalf("%d words", len(words))
	}
	if words[0] != "abacus" || words[len(words)-1] != "zoom" {
		t.Errorf("first %q, last %q", words[0], words[len(words)-1])
	}
	if _, err := parseWordlist(strings.Replace(effLargeWordlist, "11112\tabdomen", "11112\tabacus", 1)); err == nil {
		t.Error("a repeated word was accepted")
	}
	if _, err := parseWordlist(strings.Replace(effLargeWordlist, "11112\t", "11113\t", 1)); err == nil {
		t.Error("a line out of dice order was accepted")
	}
	if _, err := parseWordlist(strings.TrimSuffix(effLargeWordlist, "66666\tzoom\n")); err == nil {
		t.Error("a short list was accepted")
	}
}

func TestUniformIndexHasNoBias(t *testing.T) {
	// Every two-byte value once: each index must come out exactly as often as every other, the values that land
	// above the list drawing again instead of wrapping onto its first words.
	var allValues bytes.Buffer
	for value := range 1 << 16 {
		_ = binary.Write(&allValues, binary.BigEndian, uint16(value))
	}
	countByIndex := make([]int, PassphraseWordCount)
	for {
		index, err := uniformIndex(&allValues, PassphraseWordCount)
		if err != nil {
			break
		}
		countByIndex[index]++
	}
	for index, count := range countByIndex {
		if count != 8 {
			t.Fatalf("index %d came out %d times, want 8", index, count)
		}
	}
	for _, limit := range []int{0, -1} {
		if _, err := uniformIndex(&allValues, limit); err == nil {
			t.Errorf("limit %d accepted", limit)
		}
	}
	if index, err := uniformIndex(&bytes.Buffer{}, 1); err != nil || index != 0 {
		t.Errorf("limit 1 = %d, %v", index, err)
	}
}

func TestPassphraseReachesEveryWord(t *testing.T) {
	// Feeding the generator each index in turn shows every word can be chosen.
	words := passphraseWords()
	var indexes bytes.Buffer
	for index := range PassphraseWordCount {
		_ = binary.Write(&indexes, binary.BigEndian, uint16(index))
	}
	config := GeneratorConfig{Kind: GeneratorPassphrase, Words: 3, Separator: " "}
	seen := map[string]bool{}
	for indexes.Len() > 0 {
		passphrase, err := generatePassphrase(&indexes, config)
		if err != nil {
			break
		}
		for _, word := range strings.Split(passphrase, " ") {
			seen[word] = true
		}
	}
	for _, word := range words[:PassphraseWordCount/3*3] {
		if !seen[word] {
			t.Fatalf("%q never chosen", word)
		}
	}
}

func TestGeneratePassphrase(t *testing.T) {
	// Four words hold a hyphen; join them before splitting at the separator, which may be a hyphen too.
	words := map[string]bool{}
	var hyphenated []string
	for _, word := range passphraseWords() {
		joined := strings.ReplaceAll(word, "-", "")
		words[joined] = true
		if joined != word {
			hyphenated = append(hyphenated, word, joined, strings.ToUpper(word[:1])+word[1:], strings.ToUpper(joined[:1])+joined[1:])
		}
	}
	if len(hyphenated) != 4*4 {
		t.Fatalf("hyphenated words: %q", hyphenated)
	}
	joinHyphenated := strings.NewReplacer(hyphenated...)
	for _, config := range []GeneratorConfig{
		DefaultPassphraseConfig(),
		{Kind: GeneratorPassphrase, Words: 3, Separator: "."},
		{Kind: GeneratorPassphrase, Words: 20, Separator: " ", Capitalize: true},
		{Kind: GeneratorPassphrase, Words: 6, Separator: "_", Number: true},
		{Kind: GeneratorPassphrase, Words: 4, Separator: PassphraseSeparatorDigit, Capitalize: true, Number: true},
	} {
		seen := map[string]bool{}
		for range 30 {
			passphrase, err := GeneratePassword(config)
			if err != nil {
				t.Fatalf("%+v: %v", config, err)
			}
			seen[passphrase] = true
			passphrase = joinHyphenated.Replace(passphrase)
			separator := config.Separator
			if separator == PassphraseSeparatorDigit {
				separator = "#"
				passphrase = strings.Map(func(character rune) rune {
					if unicode.IsDigit(character) {
						return '#'
					}
					return character
				}, passphrase)
				if config.Number {
					// The number at a word's end then reads as a second separator; fold it back.
					passphrase = strings.TrimSuffix(strings.ReplaceAll(passphrase, "##", "#"), "#")
				}
			}
			parts := strings.Split(passphrase, separator)
			if len(parts) != config.Words {
				t.Fatalf("%+v: %q has %d words", config, passphrase, len(parts))
			}
			digitCount := 0
			for _, part := range parts {
				word := strings.TrimRight(part, "0123456789")
				digitCount += len(part) - len(word)
				if config.Capitalize {
					if !unicode.IsUpper(rune(word[0])) {
						t.Errorf("%+v: %q is not capitalized", config, word)
					}
					word = strings.ToLower(word[:1]) + word[1:]
				}
				if !words[word] {
					t.Errorf("%+v: %q is not in the wordlist", config, word)
				}
			}
			if config.Separator != PassphraseSeparatorDigit && digitCount != map[bool]int{false: 0, true: 1}[config.Number] {
				t.Errorf("%+v: %q has %d digits", config, passphrase, digitCount)
			}
		}
		if len(seen) != 30 {
			t.Errorf("%+v: duplicate passphrases", config)
		}
	}
}

func TestGeneratePassphraseRejectsBadConfig(t *testing.T) {
	for _, config := range []GeneratorConfig{
		{Kind: GeneratorPassphrase, Words: 2, Separator: "-"},
		{Kind: GeneratorPassphrase, Words: 21, Separator: "-"},
		{Kind: GeneratorPassphrase, Words: 5, Separator: "/"},
		{Kind: GeneratorPassphrase, Words: 5},
		{Kind: "pin", Length: 24},
	} {
		if passphrase, err := GeneratePassword(config); err == nil {
			t.Errorf("%+v accepted: %q", config, passphrase)
		}
	}
}

func TestPassphraseEntropyBits(t *testing.T) {
	perWord := math.Log2(7776)
	for _, testCase := range []struct {
		config GeneratorConfig
		bits   float64
	}{
		{DefaultPassphraseConfig(), 5 * perWord},
		{GeneratorConfig{Kind: GeneratorPassphrase, Words: 3, Separator: " ", Capitalize: true}, 3 * perWord},
		{GeneratorConfig{Kind: GeneratorPassphrase, Words: 6, Separator: "-", Number: true}, 6*perWord + math.Log2(60)},
		{GeneratorConfig{Kind: GeneratorPassphrase, Words: 4, Separator: PassphraseSeparatorDigit}, 4*perWord + 3*math.Log2(10)},
		{GeneratorConfig{Kind: GeneratorPassphrase, Words: 2, Separator: "-"}, 0},
	} {
		if got := PassphraseEntropyBits(testCase.config); math.Abs(got-testCase.bits) > 1e-9 {
			t.Errorf("%+v: %.3f bits, want %.3f", testCase.config, got, testCase.bits)
		}
	}
	if bits := PassphraseEntropyBits(DefaultPassphraseConfig()); bits < 64.6 || bits > 64.7 {
		t.Errorf("five words = %.2f bits, want about 64.6", bits)
	}
}

func TestGeneratorConfigFromBeforePassphrases(t *testing.T) {
	// A config saved before passphrases has no Kind and still makes the same password.
	var config GeneratorConfig
	if err := json.Unmarshal([]byte(`{"Length":20,"Digits":true,"Symbols":false}`), &config); err != nil {
		t.Fatal(err)
	}
	if config.Kind != "" || config.Length != 20 || !config.Digits || config.Symbols {
		t.Fatalf("decoded %+v", config)
	}
	password, err := GeneratePassword(config)
	if err != nil || len(password) != 20 || strings.ContainsAny(password, symbolClass) {
		t.Fatalf("password %q, %v", password, err)
	}

	encoded, err := json.Marshal(DefaultPassphraseConfig())
	if err != nil {
		t.Fatal(err)
	}
	var decoded GeneratorConfig
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded != DefaultPassphraseConfig() {
		t.Fatalf("round trip %s = %+v, %v", encoded, decoded, err)
	}
}
