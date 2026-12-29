package textguard_test

import (
	"strings"
	"testing"

	"github.com/fmind/cli/v9/internal/textguard"
)

func TestControlDetectionAndEscaping(t *testing.T) {
	t.Parallel()

	for _, clean := range []string{"", "plain text\twith\nCRLF\r\n", "café 日本語"} {
		if textguard.HasControlChars(clean) {
			t.Errorf("HasControlChars(%q) = true, want false", clean)
		}
	}
	for _, dirty := range []string{"\x00", "\x1b[31m", "\r", "a\r\r\nb", "\x7f", "\x9b2J", "\xff", "\u009b2J", "\u061c", "\u200e", "\u2028", "\u2029", "\u202e", "\u2066"} {
		if !textguard.HasControlChars(dirty) {
			t.Errorf("HasControlChars(%q) = false, want true", dirty)
		}
	}

	esc := textguard.EscapeControlChars("a\r\nb\rc\xff\x1b\u202e\u2028")
	for _, want := range []string{"a\r\nb", `\r`, `\xff`, `\x1b`, `\u202e`, `\u2028`} {
		if !strings.Contains(esc, want) {
			t.Errorf("EscapeControlChars = %q, missing %q", esc, want)
		}
	}

	jsonEsc := string(textguard.EscapeJSONControls([]byte("a\r\nb\rc\x7f\u2028\u2029")))
	for _, want := range []string{"a\r\nb", `\u000d`, `\u007f`, `\u2028`, `\u2029`} {
		if !strings.Contains(jsonEsc, want) {
			t.Errorf("EscapeJSONControls = %q, missing %q", jsonEsc, want)
		}
	}
}
