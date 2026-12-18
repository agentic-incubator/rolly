package pagerules

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

// The rolodex page sorted its list with the browser's localeCompare, which is not plain alphabetical
// order: "Émile" sorts beside "Emile" instead of after "Zoe", and a space, a hyphen and a full stop
// each have a place before the digits. Go's standard library has no such sort, so the rules are kept
// here as a table (collation_table.go) made by asking a JavaScript engine. testdata/collation_golden.json
// holds that engine's order for made-up strings, and the tests check this code against it.
//
// The table covers Latin, Greek and Cyrillic letters, digits, punctuation and common symbols. For the
// rest the order is close but not promised: other scripts sort after those three, by code point,
// with Korean before Japanese kana before Chinese characters; symbols the table does not list (most
// emoji) sort just before the digits.

// collationElement is one unit of a character's place in the sort.
type collationElement struct {
	primary   uint16 // the letter, ignoring accents and case; 0 means this unit is an accent only
	secondary uint8  // the accent; 1 means none
	tertiary  uint8  // what is left, such as ª against a; 1 means the plain form
}

// How a primary weight is laid out: the table's rank in the high bits, room below for characters the
// table does not list.
const collationShift = 24

func unlistedElements(r rune) (uint64, bool) {
	switch {
	case unicode.Is(unicode.M, r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Cc, r), r >= 0xfe00 && r <= 0xfe0f, r >= 0xe0100 && r <= 0xe01ef:
		return 0, false // accents, joiners and variation marks are ignored
	case unicode.IsLetter(r), unicode.IsDigit(r):
		bucket := uint64(0)
		switch {
		case unicode.Is(unicode.Hangul, r):
			bucket = 1
		case unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r):
			bucket = 2
		case unicode.Is(unicode.Han, r):
			bucket = 3
		}
		return (collationMaxPrimary+1)<<collationShift | bucket<<21 | uint64(r), true //nolint:gosec // G115: a character number is never negative
	default:
		return collationZeroRank<<collationShift - 1<<22 + uint64(r), true //nolint:gosec // G115: a character number is never negative
	}
}

// CollationKey turns s into a key such that comparing two keys as plain strings gives the page's sort
// order. Two strings the page treats as equal (they differ only in what the sort ignores) get the
// same key.
func CollationKey(s string) string {
	var primary, secondary, tertiary []byte
	for _, r := range s {
		elements, listed := collationTable[r]
		if !listed {
			if w, ok := unlistedElements(r); ok {
				primary = binary.BigEndian.AppendUint64(primary, w)
				secondary = append(secondary, 1)
				tertiary = append(tertiary, 1)
			}
			continue
		}
		for _, e := range elements {
			if e.primary != 0 {
				primary = binary.BigEndian.AppendUint64(primary, uint64(e.primary)<<collationShift)
			}
			secondary = append(secondary, e.secondary)
			tertiary = append(tertiary, e.tertiary)
		}
	}
	// A level ends with zeros, which sort before every weight, so a shorter string sorts first.
	var b strings.Builder
	b.Grow(len(primary) + len(secondary) + len(tertiary) + 10)
	b.Write(primary)
	b.Write(make([]byte, 8))
	b.Write(secondary)
	b.WriteByte(0)
	b.Write(tertiary)
	return b.String()
}

// Compare is the page's localeCompare: negative when a sorts before b, zero when the sort treats them
// as the same, positive otherwise.
func Compare(a, b string) int {
	if a == b {
		return 0
	}
	return strings.Compare(CollationKey(a), CollationKey(b))
}

// FoldASCII is the duplicate finder's way of making names comparable: accents are dropped, letters
// are lower-cased, and everything that is not a to z or 0 to 9 is removed.
func FoldASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + 'a' - 'A')
		case r >= 0x80:
			b.WriteString(asciiFold[r])
		}
	}
	return b.String()
}

// CompareUTF16 compares two strings the way JavaScript's < does: by UTF-16 code units. It differs
// from comparing Go strings only for characters outside the basic plane, such as most emoji.
func CompareUTF16(a, b string) int {
	return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
}
