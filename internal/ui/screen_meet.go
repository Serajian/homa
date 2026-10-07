package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/Serajian/homa/internal/peer"
	"github.com/Serajian/homa/internal/session"
)

// meetStage is where a meeting has got to. It only ever moves forward, and
// every stage has a way out that leaves nothing behind.
type meetStage int

const (
	meetChoose   meetStage = iota // make a code, or type one
	meetWaiting                   // a code is up and somebody may call in
	meetCalling                   // dialing the code somebody gave us
	meetConfirm                   // both sides are here; two people compare
	meetSwapping                  // confirmed, addresses crossing
)

// meetModel is the meeting screen. The work happens in commands; this is
// only what is on the screen while it does.
type meetModel struct {
	stage meetStage
	code  string
	until time.Time // when the code stops working

	them session.Them // filled at meetConfirm

	// lv is what this meeting owns below the screen, and meeting is the
	// handshake itself once both sides are connected. Both are let go of
	// on every way out of the screen.
	lv      *live
	meeting *session.Meeting

	// addr and key are what the far side gave once both confirmed, held
	// until the person has named them. The key is worth as much as the
	// address: a contact saved with one is recognized by name the first
	// time they call, instead of arriving as a stranger.
	addr   string
	pubKey string
}

// done lets go of everything the meeting owns. Every way off this screen
// goes through it, and it is safe to call twice.
func (mm *meetModel) done() {
	if mm == nil {
		return
	}
	if mm.meeting != nil {
		_ = mm.meeting.Close()
		mm.meeting = nil
	}
	mm.lv.close()
	mm.lv = nil
}

// meetAction is what a key on the meeting screen asks for.
type meetAction int

const (
	meetNothing meetAction = iota
	meetMakeCode
	meetTypeCode
	meetAccept
	meetRefuse
	meetLeave
)

// key turns a keypress into an action. Only the keys the current stage
// offers do anything; everything else is nothing, because a meeting is the
// one screen where a stray key could hand an address to a stranger.
func (mm *meetModel) key(k string) meetAction {
	switch mm.stage {
	case meetChoose:
		switch k {
		case "1":
			return meetMakeCode
		case "2":
			return meetTypeCode
		}
		return meetLeave

	case meetConfirm:
		switch k {
		case "y":
			return meetAccept
		case "n", keyEsc:
			return meetRefuse
		}
		return meetNothing

	default:
		// Waiting, calling, swapping: esc gives up, and nothing else
		// should. A meeting in flight must not be ended by a keystroke
		// meant for another screen.
		if k == keyEsc {
			return meetLeave
		}
		return meetNothing
	}
}

// left is how much of the code's life remains, rounded to a second so the
// line does not jitter.
func (mm *meetModel) left() time.Duration {
	if mm.until.IsZero() {
		return 0
	}
	return max(time.Until(mm.until).Round(time.Second), 0)
}

func (mm *meetModel) view(st *styles, width int) string {
	var b strings.Builder
	b.WriteString("\n  " + st.you.Render("meet") + "\n\n")

	wrap := func(s string) string { return para(st, width, s) }

	switch mm.stage {
	case meetChoose:
		b.WriteString(wrap(
			"Two people who have no way to send each other an address can " +
				"meet with a short code, said out loud. One of you makes the " +
				"code, the other types it.",
		))
		b.WriteString("\n\n")
		b.WriteString(renderGroups(st, [][]menuItem{
			{
				{key: "1", text: "make a code and wait"},
				{key: "2", text: "type the code they gave me"},
			},
			{{key: keyEsc, text: wordBack, quiet: true}},
		}, -1))

	case meetWaiting:
		b.WriteString(markInfo + st.label.Render("YOUR CODE") + "\n")
		b.WriteString(markInfo + st.you.Render(peer.FormatMeetCode(mm.code)) + "\n\n")
		b.WriteString(wrap(fmt.Sprintf(
			"Say it to them, and have them press 2 here. It works for %s.",
			humanLeft(mm.left()),
		)))
		b.WriteString("\n\n" + wrap(st.dim.Render("waiting for them to call in…")) + "\n")

	case meetCalling:
		b.WriteString(markInfo + st.label.Render("CODE") + "\n")
		b.WriteString(markInfo + st.you.Render(peer.FormatMeetCode(mm.code)) + "\n\n")
		b.WriteString(wrap(st.dim.Render("calling the meeting…")) + "\n")

	case meetConfirm:
		b.WriteString(wrap("Somebody is here, calling themselves " + mm.them.Nick + "."))
		b.WriteString("\n\n")
		b.WriteString(markInfo + st.label.Render("FINGERPRINT") + "\n")
		b.WriteString(markInfo + st.you.Render(mm.them.Fingerprint) + "\n\n")
		b.WriteString(wrap(
			"Read it to them. If they are seeing the same three pairs, it is " +
				"them, and your addresses can cross. If not, somebody else " +
				"answered: say no.",
		))
		b.WriteString("\n\n")
		b.WriteString(renderGroups(st, [][]menuItem{{
			{key: "y", text: "it matches — swap addresses"},
			{key: "n", text: "it does not match", quiet: true},
		}}, -1))

	case meetSwapping:
		b.WriteString(wrap(st.dim.Render("swapping addresses…")) + "\n")
	}

	return b.String()
}

// footer is the key line for the stage on screen.
func (mm *meetModel) footer() []string {
	switch mm.stage {
	case meetChoose:
		return []string{"1", "make", "2", "type", "Esc", "back"}
	case meetConfirm:
		return []string{"y", "matches", "n", "no"}
	default:
		return []string{"Esc", "give up"}
	}
}

// para wraps a paragraph to the screen and indents it the way every other
// line homa says is indented. The page screen does the same thing; this is
// that, where a stage needs it mid-screen.
func para(_ *styles, width int, s string) string {
	body := lipgloss.NewStyle().Width(max(width-4, 24)).Render(s)
	return markInfo + strings.ReplaceAll(body, "\n", "\n"+markInfo)
}

// humanLeft says a remaining time the way a person would: minutes and
// seconds while there are minutes, seconds alone at the end.
func humanLeft(d time.Duration) string {
	if d <= 0 {
		return "no time at all"
	}
	if m := int(d.Minutes()); m > 0 {
		return fmt.Sprintf("%dm %02ds", m, int(d.Seconds())%60)
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}
