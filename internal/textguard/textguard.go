// Package textguard detects and escapes terminal control, bare carriage-return,
// Unicode line-separator, and bidirectional spoofing characters.
package textguard

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// IsControlRune reports whether r is a terminal control, C1, DEL, Unicode line/paragraph separator, or bidi spoof rune.
// Tabs and LF are allowed; bare CR is checked separately by HasControlChars.
func IsControlRune(r rune) bool {
	if r <= 0x08 || r == 0x0b || r == 0x0c || (r >= 0x0e && r <= 0x1f) {
		return true
	}
	if r >= 0x7f && r <= 0x9f {
		return true
	}
	return r == 0x061c || r == 0x200e || r == 0x200f || r == 0x2028 || r == 0x2029 || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// HasControlChars reports whether s contains disallowed terminal control characters,
// bare carriage returns (CR not followed by LF), or Unicode bidirectional spoof characters.
func HasControlChars(s string) bool {
	for i := 0; i < len(s); {
		b := s[i]
		if (b >= 0x20 && b <= 0x7e) || b == '\t' || b == '\n' {
			i++
			continue
		}
		if b == '\r' {
			if i+1 >= len(s) || s[i+1] != '\n' {
				return true
			}
			i += 2
			continue
		}
		if b < 0x80 {
			return true
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return true
		}
		if IsControlRune(r) {
			return true
		}
		i += size
	}
	return false
}

// EscapeControlChars escapes control, C1, DEL, bidi, and bare CR characters for safe stderr display.
func EscapeControlChars(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\r' {
			if i+1 >= len(s) || s[i+1] != '\n' {
				b.WriteString(`\r`)
				i++
				continue
			}
			b.WriteString("\r\n")
			i += 2
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\x%02x`, s[i])
			i++
			continue
		}
		if IsControlRune(r) {
			writeEscapedRune(&b, r)
			i += size
			continue
		}
		b.WriteString(s[i : i+size])
		i += size
	}
	return b.String()
}

// EscapeJSONControls escapes any literal C0, C1, DEL, or bidi control runes remaining in JSON text.
func EscapeJSONControls(raw []byte) []byte {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); {
		if raw[i] == '\r' {
			if i+1 >= len(raw) || raw[i+1] != '\n' {
				b.WriteString(`\u000d`)
				i++
				continue
			}
			b.WriteString("\r\n")
			i += 2
			continue
		}
		r, size := utf8.DecodeRune(raw[i:])
		if IsControlRune(r) {
			fmt.Fprintf(&b, `\u%04x`, r)
			i += size
			continue
		}
		b.Write(raw[i : i+size])
		i += size
	}
	return []byte(b.String())
}

func writeEscapedRune(b *strings.Builder, r rune) {
	if r <= 0xff {
		fmt.Fprintf(b, `\x%02x`, r)
		return
	}
	fmt.Fprintf(b, `\u%04x`, r)
}
