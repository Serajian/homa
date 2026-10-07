package ui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/Serajian/homa/internal/session"
)

func TestMeetKeysPerStage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		stage meetStage
		key   string
		want  meetAction
	}{
		{meetChoose, "1", meetMakeCode},
		{meetChoose, "2", meetTypeCode},
		{meetChoose, "x", meetLeave}, // any other key leaves the screen
		{meetChoose, keyEsc, meetLeave},

		{meetConfirm, "y", meetAccept},
		{meetConfirm, "n", meetRefuse},
		{meetConfirm, keyEsc, meetRefuse},

		// The stages that are waiting on the network take esc and
		// nothing else: a stray key must not end a meeting in flight,
		// and must certainly not confirm one.
		{meetWaiting, keyEsc, meetLeave},
		{meetWaiting, "y", meetNothing},
		{meetWaiting, "1", meetNothing},
		{meetCalling, "y", meetNothing},
		{meetCalling, keyEsc, meetLeave},
		{meetSwapping, "y", meetNothing},
		{meetSwapping, "n", meetNothing},
	}

	for _, c := range cases {
		mm := &meetModel{stage: c.stage}
		if got := mm.key(c.key); got != c.want {
			t.Errorf("stage %d, key %q → %v, want %v", c.stage, c.key, got, c.want)
		}
	}
}

// TestMeetConfirmTakesNoStrayKey is the same claim as a case above, said
// on its own because it is the one that matters: the only key that hands
// over an address is y.
func TestMeetConfirmTakesNoStrayKey(t *testing.T) {
	t.Parallel()

	mm := &meetModel{stage: meetConfirm}
	for _, k := range []string{"enter", " ", "Y", "1", "a", "tab", "q"} {
		if got := mm.key(k); got == meetAccept {
			t.Errorf("key %q confirmed a meeting", k)
		}
	}
}

func TestMeetViewShowsTheCode(t *testing.T) {
	t.Parallel()

	mm := &meetModel{
		stage: meetWaiting,
		code:  "418203",
		until: time.Now().Add(2*time.Minute + 47*time.Second),
	}
	got := stripANSI(mm.view(newStyles(true), 72))

	for _, want := range []string{"YOUR CODE", "418 203", "2m 47s", "waiting"} {
		if !strings.Contains(got, want) {
			t.Errorf("the waiting screen does not say %q:\n%s", want, got)
		}
	}
}

func TestMeetViewShowsTheFingerprintAndTheChoice(t *testing.T) {
	t.Parallel()

	mm := &meetModel{
		stage: meetConfirm,
		them:  session.Them{Nick: "sara", Fingerprint: "K7-M2-Q9"},
	}
	got := stripANSI(mm.view(newStyles(true), 72))

	for _, want := range []string{"sara", "FINGERPRINT", "K7-M2-Q9", "y", "n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the confirm screen does not say %q:\n%s", want, got)
		}
	}

	// The screen has to say what to do with the fingerprint, not just
	// print it: it is the only thing standing between a meeting and a
	// stranger.
	if !strings.Contains(got, "Read it to them") {
		t.Errorf("the confirm screen does not say to read it out:\n%s", got)
	}
}

// The code is on the screen for somebody to read down a phone line, so it
// must survive a terminal too narrow for the paragraph around it.
func TestMeetViewAtANarrowWidth(t *testing.T) {
	t.Parallel()

	mm := &meetModel{stage: meetWaiting, code: "418203", until: time.Now().Add(time.Minute)}
	got := stripANSI(mm.view(newStyles(true), 30))

	if !strings.Contains(got, "418 203") {
		t.Errorf("a narrow screen lost the code:\n%s", got)
	}
	// Display width, not bytes: the lines carry an ellipsis and a bullet,
	// and counting bytes would fail a line that fits.
	for _, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w > 30 {
			t.Errorf("line of width %d at width 30: %q", w, line)
		}
	}
}

func TestMeetFooterFollowsTheStage(t *testing.T) {
	t.Parallel()

	if got := (&meetModel{stage: meetConfirm}).footer(); len(got) == 0 ||
		!strings.Contains(strings.Join(got, " "), "matches") {
		t.Errorf("the confirm footer does not offer the choice: %v", got)
	}
	if got := (&meetModel{stage: meetWaiting}).footer(); !strings.Contains(
		strings.Join(got, " "), "give up") {
		t.Errorf("the waiting footer does not offer a way out: %v", got)
	}
}

func TestHumanLeft(t *testing.T) {
	t.Parallel()

	cases := map[time.Duration]string{
		0:                              "no time at all",
		-time.Second:                   "no time at all",
		45 * time.Second:               "45s",
		time.Minute:                    "1m 00s",
		2*time.Minute + 47*time.Second: "2m 47s",
		3 * time.Minute:                "3m 00s",
	}
	for d, want := range cases {
		if got := humanLeft(d); got != want {
			t.Errorf("humanLeft(%s) = %q, want %q", d, got, want)
		}
	}
}

func TestMeetLeftIsNeverNegative(t *testing.T) {
	t.Parallel()

	mm := &meetModel{until: time.Now().Add(-time.Minute)}
	if got := mm.left(); got != 0 {
		t.Errorf("left() = %s on an expired code, want 0", got)
	}
	if got := (&meetModel{}).left(); got != 0 {
		t.Errorf("left() = %s with no deadline, want 0", got)
	}
}

func TestMeetDoneIsSafeTwice(t *testing.T) {
	t.Parallel()

	// Every exit from the screen calls it, and more than one can happen:
	// a key, and a failure arriving from the goroutine behind it.
	var mm *meetModel
	mm.done() // on a nil model, which is what a late message finds

	mm = &meetModel{stage: meetWaiting}
	mm.done()
	mm.done()
}

func TestCheckMeetCode(t *testing.T) {
	t.Parallel()

	if err := checkMeetCode("418 203"); err != nil {
		t.Errorf("a formatted code was refused: %v", err)
	}
	if err := checkMeetCode("41820"); err == nil {
		t.Error("a short code was accepted")
	}
	if err := checkMeetCode(""); err == nil {
		t.Error("an empty code was accepted")
	}
	// The message is what somebody reads under the field, so it has to
	// say what is wrong rather than name a package.
	err := checkMeetCode("abc")
	if err == nil {
		t.Fatal("letters were accepted as a code")
	}
	if strings.HasPrefix(err.Error(), "peer:") {
		t.Errorf("the field shows a package prefix: %v", err)
	}
}

func TestCheckContactName(t *testing.T) {
	t.Parallel()

	if err := checkContactName(""); err == nil {
		t.Error("an empty name was accepted")
	}
	if err := checkContactName("sara"); err != nil {
		t.Errorf("a name was refused: %v", err)
	}
}
