package item

// The passphrase generator draws its words from the EFF Large Wordlist for Passphrases (eff_large_wordlist.txt), by
// the Electronic Frontier Foundation, https://www.eff.org/dice, released under the Creative Commons Attribution 3.0
// United States license (CC BY 3.0 US, https://creativecommons.org/licenses/by/3.0/us/). The file is embedded
// unchanged: 7776 lines of a five-dice code, a tab and a word.

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Generator kinds. An empty kind, as in every config from before passphrases, is a password.
const (
	GeneratorPassword   = "password"
	GeneratorPassphrase = "passphrase"
)

const (
	MinPassphraseWords     = 3
	MaxPassphraseWords     = 20
	DefaultPassphraseWords = 5
	// PassphraseWordCount is the number of words in the EFF large wordlist: every five-dice roll names one.
	PassphraseWordCount = 7776
	// PassphraseSeparatorDigit puts a random digit between each pair of words instead of a fixed character.
	PassphraseSeparatorDigit   = "digit"
	DefaultPassphraseSeparator = "-"
)

//go:embed eff_large_wordlist.txt
var effLargeWordlist string

var passphraseWords = sync.OnceValue(func() []string {
	words, err := parseWordlist(effLargeWordlist)
	if err != nil {
		panic(err)
	}
	return words
})

// parseWordlist reads the EFF format: one "<five dice>\t<word>" line per word, in dice order, every word unique and
// lower-case a to z or a hyphen (four words, such as "drop-down", have one).
func parseWordlist(text string) ([]string, error) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != PassphraseWordCount {
		return nil, fmt.Errorf("item: wordlist has %d lines, want %d", len(lines), PassphraseWordCount)
	}
	words := make([]string, 0, len(lines))
	seen := make(map[string]bool, len(lines))
	for index, line := range lines {
		dice, word, isFound := strings.Cut(line, "\t")
		if !isFound || dice != diceCode(index) || word == "" || seen[word] {
			return nil, fmt.Errorf("item: wordlist line %d is %q", index+1, line)
		}
		for _, character := range word {
			if (character < 'a' || character > 'z') && character != '-' {
				return nil, fmt.Errorf("item: wordlist line %d is %q", index+1, line)
			}
		}
		seen[word] = true
		words = append(words, word)
	}
	return words, nil
}

// diceCode is the five dice, each 1 to 6, that name the word at index in the EFF list.
func diceCode(index int) string {
	code := make([]byte, 5)
	for position := 4; position >= 0; position-- {
		code[position] = byte('1' + index%6)
		index /= 6
	}
	return string(code)
}

// PassphraseSeparators lists the separators a passphrase may use, the default first.
func PassphraseSeparators() []string {
	return []string{DefaultPassphraseSeparator, ".", "_", " ", ",", PassphraseSeparatorDigit}
}

// DefaultPassphraseConfig is the passphrase the apps start with: five words joined by hyphens.
func DefaultPassphraseConfig() GeneratorConfig {
	return GeneratorConfig{Kind: GeneratorPassphrase, Words: DefaultPassphraseWords, Separator: DefaultPassphraseSeparator}
}

func validatePassphraseConfig(config GeneratorConfig) error {
	if config.Words < MinPassphraseWords || config.Words > MaxPassphraseWords {
		return fmt.Errorf("item: a passphrase has %d to %d words", MinPassphraseWords, MaxPassphraseWords)
	}
	if !slices.Contains(PassphraseSeparators(), config.Separator) {
		return fmt.Errorf("item: unknown passphrase separator %q", config.Separator)
	}
	return nil
}

// PassphraseEntropyBits is how many bits of randomness a passphrase from config holds: log2(7776) per word, log2(10)
// per digit separator, and log2(10 × words) for a number added to one of the words. Capitalizing adds none.
func PassphraseEntropyBits(config GeneratorConfig) float64 {
	if validatePassphraseConfig(config) != nil {
		return 0
	}
	entropy := float64(config.Words) * math.Log2(PassphraseWordCount)
	if config.Separator == PassphraseSeparatorDigit {
		entropy += float64(config.Words-1) * math.Log2(10)
	}
	if config.Number {
		entropy += math.Log2(float64(10 * config.Words))
	}
	return entropy
}

func generatePassphrase(reader io.Reader, config GeneratorConfig) (string, error) {
	if err := validatePassphraseConfig(config); err != nil {
		return "", err
	}
	wordlist := passphraseWords()
	words := make([]string, config.Words)
	for i := range words {
		index, err := uniformIndex(reader, len(wordlist))
		if err != nil {
			return "", err
		}
		words[i] = wordlist[index]
		if config.Capitalize {
			words[i] = string(unicode.ToUpper(rune(words[i][0]))) + words[i][1:]
		}
	}
	if config.Number {
		position, err := uniformIndex(reader, len(words))
		if err != nil {
			return "", err
		}
		digit, err := uniformIndex(reader, 10)
		if err != nil {
			return "", err
		}
		words[position] += string(rune('0' + digit))
	}
	if config.Separator != PassphraseSeparatorDigit {
		return strings.Join(words, config.Separator), nil
	}
	var passphrase strings.Builder
	for i, word := range words {
		if i > 0 {
			digit, err := uniformIndex(reader, 10)
			if err != nil {
				return "", err
			}
			passphrase.WriteByte(byte('0' + digit))
		}
		passphrase.WriteString(word)
	}
	return passphrase.String(), nil
}

// uniformIndex returns an integer in [0, limit) with every value equally likely: it reads just enough random bits to
// cover limit and draws again when they land at or above it, so no value is favored the way a modulo would favor some.
func uniformIndex(reader io.Reader, limit int) (int, error) {
	if limit <= 0 || limit > math.MaxInt32 {
		return 0, errors.New("item: invalid random limit")
	}
	bitCount := bits.Len32(uint32(limit - 1))
	buffer := make([]byte, (bitCount+7)/8)
	for {
		if _, err := io.ReadFull(reader, buffer); err != nil {
			return 0, err
		}
		value := 0
		for _, octet := range buffer {
			value = value<<8 | int(octet)
		}
		value &= 1<<bitCount - 1
		if value < limit {
			return value, nil
		}
	}
}

func generateSecurePassphrase(config GeneratorConfig) (string, error) {
	return generatePassphrase(rand.Reader, config)
}
