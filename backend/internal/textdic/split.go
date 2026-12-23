package textdic

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const ideographicSpace rune = 0x3000

func isJapanese(r rune) bool {
	return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) ||
		(r >= 0x3001 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

func canStartLine(r rune) bool {
	return (r <= unicode.MaxASCII && unicode.IsLetter(r)) || unicode.IsNumber(r) ||
		isJapanese(r) || strings.ContainsRune("-;:\\([", r)
}

func splitLine(line string) (front, back string) {
	cut := len(line)
	wordStart, lower := 0, 0
	for i, r := range line {
		if r == '\t' || r == ideographicSpace {
			return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+utf8.RuneLen(r):])
		}
		if isJapanese(r) {
			if cut == len(line) {
				cut = i
				if wordStart > 0 && lower < 2 {
					cut = wordStart
				}
			}
			break
		}
		// A later explicit separator takes precedence over a bracket.
		if (r == '(' || r == '[') && i == wordStart && cut == len(line) {
			cut = i
		}
		if unicode.IsSpace(r) {
			wordStart = i + utf8.RuneLen(r)
		}
		if unicode.IsLower(r) {
			lower++
		} else {
			lower = 0
		}
	}
	return strings.TrimSpace(line[:cut]), strings.TrimSpace(line[cut:])
}
