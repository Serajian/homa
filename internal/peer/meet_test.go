package peer

import (
	"strings"
	"testing"
)

func TestCleanMeetCode(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"418203", "418203", true},
		{"418 203", "418203", true},
		{"418-203", "418203", true},
		{" 418 203 ", "418203", true},
		{"000000", "000000", true},
		{"41820", "", false},
		{"4182031", "", false},
		{"", "", false},
		{"41820a", "", false},
		{"418٢٠٣", "", false}, // Persian digits are not digits here
	}

	for _, c := range cases {
		got, err := CleanMeetCode(c.in)
		if c.ok && err != nil {
			t.Errorf("CleanMeetCode(%q) = error %v, want %q", c.in, err, c.want)
			continue
		}
		if !c.ok {
			if err == nil {
				t.Errorf("CleanMeetCode(%q) = %q, want an error", c.in, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("CleanMeetCode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNewMeetCode(t *testing.T) {
	seen := make(map[string]bool)
	for range 20 {
		code, err := NewMeetCode()
		if err != nil {
			t.Fatalf("NewMeetCode: %v", err)
		}
		if _, err := CleanMeetCode(code); err != nil {
			t.Fatalf("NewMeetCode made %q, which CleanMeetCode rejects: %v", code, err)
		}
		seen[code] = true
	}

	// Twenty draws from a million colliding would mean the generator is
	// not drawing at all.
	if len(seen) < 19 {
		t.Errorf("20 codes gave %d distinct values", len(seen))
	}
}

func TestFormatMeetCode(t *testing.T) {
	if got, want := FormatMeetCode("418203"), "418 203"; got != want {
		t.Errorf("FormatMeetCode = %q, want %q", got, want)
	}
	// Anything that is not a code is left alone rather than mangled.
	if got, want := FormatMeetCode("41"), "41"; got != want {
		t.Errorf("FormatMeetCode = %q, want %q", got, want)
	}
}

// TestMeetAddrAgrees is the claim the whole feature rests on: two machines
// that only ever heard the same spoken code compute the same address.
func TestMeetAddrAgrees(t *testing.T) {
	const code = "418203"

	first, err := MeetAddr(code)
	if err != nil {
		t.Fatalf("MeetAddr: %v", err)
	}
	second, err := MeetAddr(FormatMeetCode(code))
	if err != nil {
		t.Fatalf("MeetAddr with a formatted code: %v", err)
	}

	if first != second {
		t.Fatalf("the same code gave two addresses:\n%s\n%s", first, second)
	}
	if !ValidAddr(first) {
		t.Fatalf("a derived address does not parse: %s", first)
	}

	// A derived address has to carry a pre-shared key, or the relay
	// operator could join the tunnel. A tailcat address with one is
	// markedly longer; this catches a derivation that dropped it.
	if len(first) < 128 {
		t.Errorf("derived address is %d characters, too short to carry a pre-shared key: %s",
			len(first), first)
	}
}

func TestMeetAddrDiffersPerCode(t *testing.T) {
	a, err := MeetAddr("418203")
	if err != nil {
		t.Fatalf("MeetAddr: %v", err)
	}
	b, err := MeetAddr("418204")
	if err != nil {
		t.Fatalf("MeetAddr: %v", err)
	}
	if a == b {
		t.Fatal("two different codes gave the same address")
	}

	// And one digit apart must not leave the keys looking alike.
	same := 0
	for i := range min(len(a), len(b)) {
		if a[i] == b[i] {
			same++
		}
	}
	if same > len(a)/2 {
		t.Errorf("addresses for neighboring codes share %d of %d characters", same, len(a))
	}
}

func TestMeetKeyClampsTheScalar(t *testing.T) {
	id, err := meetKey("418203")
	if err != nil {
		t.Fatalf("meetKey: %v", err)
	}

	raw := id.pk.Private.Raw32()
	if raw[0]&7 != 0 {
		t.Errorf("low three bits of the scalar are set: %#02x", raw[0])
	}
	if raw[31]&128 != 0 {
		t.Errorf("top bit of the scalar is set: %#02x", raw[31])
	}
	if raw[31]&64 == 0 {
		t.Errorf("second-top bit of the scalar is clear: %#02x", raw[31])
	}
}

func TestMeetKeyRejectsBadCode(t *testing.T) {
	if _, err := meetKey("nope"); err == nil {
		t.Fatal("meetKey took a code that is not digits")
	} else if !strings.Contains(err.Error(), "meeting code") {
		t.Errorf("error does not say what was wrong: %v", err)
	}
}
