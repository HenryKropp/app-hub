package agentproto

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCapText(t *testing.T) {
	if got := CapText("curto", 10); got != "curto" {
		t.Fatalf("%q", got)
	}
	s := strings.Repeat("ção", 100) // 2-byte ç and ã
	got := CapText(s, 50)
	if len(got) > 50 || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || !strings.HasPrefix(s, strings.TrimSuffix(got, "…")) {
		t.Fatalf("%q (%d bytes)", got, len(got))
	}
}

func TestCapKept(t *testing.T) {
	kept := make([]FileEntry, MaxKeptOnPC+5)
	got, more := CapKept(kept, 2)
	if len(got) != MaxKeptOnPC || more != 7 {
		t.Fatalf("%d %d", len(got), more)
	}
	if got, more := CapKept(kept[:3], 0); len(got) != 3 || more != 0 {
		t.Fatalf("%d %d", len(got), more)
	}
}
