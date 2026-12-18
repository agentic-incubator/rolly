// Package pagerules holds the rolodex page's text rules, ported from its JavaScript: how a name is
// split for sorting, how a LinkedIn profile link becomes a key, how a connections file is read and
// tidied. rolly must give the same answers as the page, because contact ids and merges depend on
// them. testdata/page_golden.json holds the page's own answers on made-up input, and the tests here
// check every function against it.
//
// JavaScript and Go disagree in small ways that matter here (what counts as a space, how a string is
// measured, how "İ" is lower-cased). The helpers in this file follow JavaScript.
package pagerules

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// jsSpace is what JavaScript's \s matches, written for use inside a Go character class.
const jsSpace = `\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// IsSpace reports whether r is a space to JavaScript's \s and trim().
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Trim is JavaScript's String.prototype.trim.
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// Fields splits on runs of JavaScript spaces and drops empty pieces.
func Fields(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// Lower is JavaScript's toLowerCase for the cases where it differs from Go's: a capital dotted İ
// becomes i followed by a combining dot, and a capital sigma at the end of a word becomes ς.
func Lower(s string) string {
	if !strings.ContainsAny(s, "İΣ") {
		return strings.ToLower(s)
	}
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		switch r {
		case 'İ':
			b.WriteString("i\u0307")
		case 'Σ':
			before := i > 0 && unicode.IsLetter(runes[i-1])
			after := i+1 < len(runes) && unicode.IsLetter(runes[i+1])
			if before && !after {
				b.WriteRune('ς')
			} else {
				b.WriteRune('σ')
			}
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// EncodeURIComponent is JavaScript's encodeURIComponent.
func EncodeURIComponent(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', strings.IndexByte("-_.!~*'()", c) >= 0:
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// DecodeURIComponent is JavaScript's decodeURIComponent. It reports false where JavaScript would
// throw: a broken % escape, or bytes that are not valid UTF-8.
func DecodeURIComponent(s string) (string, bool) {
	out, err := url.PathUnescape(s)
	if err != nil || !utf8.ValidString(out) {
		return "", false
	}
	return out, true
}

// hash33 is the page's hash: start at 5381, then for each UTF-16 unit of s, multiply by 33 and XOR
// the unit in, keeping 32 bits. JavaScript strings are measured in UTF-16 units, so a name with an
// emoji hashes differently if bytes or runes are used.
func hash33(s string) uint32 {
	h := uint32(5381)
	for _, u := range utf16.Encode([]rune(s)) {
		h = (h * 33) ^ uint32(u)
	}
	return h
}

var (
	reBracketed = regexp.MustCompile(`\([^\n\r\x{2028}\x{2029}]*?\)|\[[^\n\r\x{2028}\x{2029}]*?\]`)
	reTitle     = regexp.MustCompile(`(?i)\b(Dr|Mr|Mrs|Ms)\.?[` + jsSpace + `]+`)
	reSuffix    = regexp.MustCompile(`(?i),?[` + jsSpace + `]+(PhD|MBA|CPA|Jr\.?|Sr\.?|III|II)\b\.?`)
)

// NameTokens splits a name into its words for sorting, the way the page does: bracketed text is
// dropped, one leading title (Dr, Mr, Mrs, Ms) is dropped, and trailing letters such as PhD or Jr
// are dropped. The first token sorts as the first name and the last token as the last name.
func NameTokens(name string) []string {
	s := reBracketed.ReplaceAllString(name, " ")
	if loc := reTitle.FindStringIndex(s); loc != nil { // the page replaces the first match only
		s = s[:loc[0]] + s[loc[1]:]
	}
	s = reSuffix.ReplaceAllString(s, "")
	return Fields(s)
}

// FirstLast returns the lower-cased first and last name used for sorting. A one-word name has no
// last name.
func FirstLast(name string) (first, last string) {
	t := NameTokens(name)
	if len(t) > 0 {
		first = Lower(t[0])
	}
	if len(t) > 1 {
		last = Lower(t[len(t)-1])
	}
	return first, last
}

// IsPictographic reports whether r is an emoji or similar symbol (Unicode Extended_Pictographic).
func IsPictographic(r rune) bool { return unicode.Is(pictographic, r) }
