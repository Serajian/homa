//go:build live

package live

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/Serajian/homa/internal/peer"
)

// meetTimeout is how long a meeting gets to come up. A meeting always
// starts over a relay, and a cold DERP map fetch is part of it.
const meetTimeout = 90 * time.Second

// TestMeetingTunnel is the claim the meeting design rests on, checked
// against the real transport: two sides that know nothing but the same
// code reach each other.
//
// It also covers the risk the design named out loud — two tunnels alive in
// one process. The waiting side runs one and the calling side another, both
// here, which is the arrangement homa itself has while a person waits at
// the meeting screen with the normal listener still up.
func TestMeetingTunnel(t *testing.T) {
	code, err := peer.NewMeetCode()
	if err != nil {
		t.Fatalf("NewMeetCode: %v", err)
	}

	// A second meeting listener under a different code, started first and
	// never used. If tailcat could not hold two tunnels in one process,
	// this is what would fail.
	other, err := peer.NewMeetCode()
	if err != nil {
		t.Fatalf("NewMeetCode: %v", err)
	}
	spare, err := peer.MeetListen(other)
	if err != nil {
		t.Fatalf("a second meeting listener would not start: %v", err)
	}
	defer spare.Close()

	l, err := peer.MeetListen(code)
	if err != nil {
		t.Fatalf("MeetListen: %v", err)
	}
	defer l.Close()

	ctx, cancel := context.WithTimeout(context.Background(), meetTimeout)
	defer cancel()

	type accepted struct {
		got string
		err error
	}
	done := make(chan accepted, 1)

	go func() {
		conn, err := l.Accept(ctx)
		if err != nil {
			done <- accepted{err: err}
			return
		}
		defer conn.Close()

		buf := make([]byte, 5)
		if _, err := conn.Read(buf); err != nil {
			done <- accepted{err: err}
			return
		}
		if _, err := conn.Write([]byte("there")); err != nil {
			done <- accepted{err: err}
			return
		}
		done <- accepted{got: string(buf)}
	}()

	conn, err := peer.MeetDial(ctx, code)
	if err != nil {
		t.Fatalf("MeetDial: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatalf("writing to the meeting: %v", err)
	}

	buf := make([]byte, 5)
	if _, err := conn.Read(buf); err != nil {
		t.Fatalf("reading from the meeting: %v", err)
	}
	if got := string(buf); got != "there" {
		t.Errorf("the calling side read %q, want %q", got, "there")
	}

	select {
	case a := <-done:
		if a.err != nil {
			t.Fatalf("the waiting side: %v", a.err)
		}
		if a.got != "hello" {
			t.Errorf("the waiting side read %q, want %q", a.got, "hello")
		}
	case <-ctx.Done():
		t.Fatal("the waiting side never finished")
	}
}

// TestMeetingWrongCode checks that a code nobody is waiting at does not
// quietly succeed. It cannot assert how it fails — a tunnel to nowhere ends
// in a timeout rather than a refusal — only that it does not connect.
func TestMeetingWrongCode(t *testing.T) {
	code, err := peer.NewMeetCode()
	if err != nil {
		t.Fatalf("NewMeetCode: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	conn, err := peer.MeetDial(ctx, code)
	if err == nil {
		conn.Close()
		t.Fatal("dialled a meeting nobody was waiting at")
	}
}

// meetCodePattern finds the code on the waiting screen: two groups of
// three digits, which is the one thing on that screen shaped like that.
var meetCodePattern = regexp.MustCompile(`\b(\d{3}) (\d{3})\b`)

// readMeetCode waits for the waiting screen and reads the code off it.
func readMeetCode(i *instance) string {
	i.t.Helper()

	i.await("YOUR CODE")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if m := meetCodePattern.FindStringSubmatch(i.screen()); m != nil {
			return m[1] + m[2]
		}
		time.Sleep(200 * time.Millisecond)
	}
	i.t.Fatalf("%s: never showed a meeting code. Screen was:\n%s", i.name, i.screen())
	return ""
}

// fingerprintPattern finds the fingerprint on the confirm screen: three
// pairs from the meeting alphabet, joined by dashes.
var fingerprintPattern = regexp.MustCompile(
	`\b([0-9A-HJKMNP-TV-Z]{2}-[0-9A-HJKMNP-TV-Z]{2}-[0-9A-HJKMNP-TV-Z]{2})\b`,
)

func readFingerprint(i *instance) string {
	i.t.Helper()

	i.await("FINGERPRINT")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if m := fingerprintPattern.FindStringSubmatch(i.screen()); m != nil {
			return m[1]
		}
		time.Sleep(200 * time.Millisecond)
	}
	i.t.Fatalf("%s: never showed a fingerprint. Screen was:\n%s", i.name, i.screen())
	return ""
}

// TestTwoStrangersMeetWithACode is the whole feature, end to end, as two
// people would do it: nothing passes between the two machines but six
// digits that a person reads off one screen and types into the other.
func TestTwoStrangersMeetWithACode(t *testing.T) {
	alice := start(t, "alice")
	bob := start(t, "bob")

	// Neither knows the other. This is the state the feature exists for.
	alice.refute("bob")
	bob.refute("alice")

	alice.key("p")
	alice.await("meet with a code")
	alice.key("1")

	code := readMeetCode(alice)
	t.Logf("alice's code is %s", code)
	alice.snapshot("meet-waiting")

	bob.key("p")
	bob.await("meet with a code")
	bob.key("2")
	bob.await("The code they gave you")
	bob.line(code)

	// Both sides now show a fingerprint, and it has to be the same one:
	// that is what the two people are about to compare out loud.
	aliceFP := readFingerprint(alice)
	bobFP := readFingerprint(bob)
	if aliceFP != bobFP {
		t.Fatalf("the two sides show different fingerprints: alice %q, bob %q", aliceFP, bobFP)
	}
	t.Logf("both sides show the fingerprint %s", aliceFP)
	alice.snapshot("meet-fingerprint")

	// Each side says the other's announced name, so a person knows who
	// they are confirming.
	alice.await("bob")
	bob.await("alice")

	// They read it to each other, and both say yes.
	alice.key("y")
	bob.key("y")

	alice.await("What to call them")
	bob.await("What to call them")

	// The default name is what the far side announced, so Enter alone is
	// the ordinary answer.
	alice.line("")
	bob.line("")

	alice.await("bob is in your contacts")
	bob.await("alice is in your contacts")

	// And what was saved is a contact that can be called: it is in the
	// menu as one.
	alice.await("call bob")
	bob.await("call alice")

	// The name has no ~ in front of it. A contact met this way has the
	// key as well as the address, confirmed by the fingerprint, so the
	// far side is known rather than self-declared.
	alice.refute("call ~bob")
	bob.refute("call ~alice")
}

// TestAMeetingRefusedSavesNothing is the other half of the fingerprint:
// saying no has to leave both sides exactly as they were.
func TestAMeetingRefusedSavesNothing(t *testing.T) {
	alice := start(t, "alice")
	bob := start(t, "bob")

	alice.key("p")
	alice.await("meet with a code")
	alice.key("1")
	code := readMeetCode(alice)

	bob.key("p")
	bob.await("meet with a code")
	bob.key("2")
	bob.await("The code they gave you")
	bob.line(code)

	readFingerprint(alice)
	readFingerprint(bob)

	// Alice does not recognize what she is reading, and says so.
	alice.key("n")
	alice.await("called off")

	// Bob is told rather than left waiting, and neither has a contact.
	bob.await("PEOPLE")
	alice.refute("call bob")
	bob.refute("call alice")
}

// TestAMeetingCodeNobodyIsWaitingAt checks the message somebody gets for
// a code typed wrong, which is the most likely way this feature fails.
func TestAMeetingCodeNobodyIsWaitingAt(t *testing.T) {
	alice := start(t, "alice")

	alice.key("p")
	alice.await("meet with a code")
	alice.key("2")
	alice.await("The code they gave you")
	alice.line("000000")

	alice.await("calling the meeting")
	alice.awaitAny("nobody is waiting", "ran out")
}

// TestAMeetingCodeIsCheckedWhereItIsTyped checks that a code which is not
// a code is refused in the field, without a minute of calling nowhere.
func TestAMeetingCodeIsCheckedWhereItIsTyped(t *testing.T) {
	alice := start(t, "alice")

	alice.key("p")
	alice.await("meet with a code")
	alice.key("2")
	alice.await("The code they gave you")
	alice.line("12")

	alice.await("6 digits")
	alice.refute("calling the meeting")
}
