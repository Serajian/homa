package ui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/Serajian/homa/internal/contacts"
	"github.com/Serajian/homa/internal/peer"
	"github.com/Serajian/homa/internal/session"
)

// The meeting screen, from the model's side. It is kept apart from the
// rest of the model because it is the one flow with something below it
// that has to be let go of: a second tunnel, derived from a code anybody
// could guess, which must not outlive the screen.

func (m model) updateMeet(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.meet.key(msg.String()) {
	case meetMakeCode:
		m.meet.stage = meetWaiting
		return m, tea.Batch(meetHost(m.ctx, m.deps, m.send), meetTick())

	case meetTypeCode:
		return m.openForm(formMeetCode, newForm("meet",
			field{label: "The code they gave you", check: checkMeetCode},
		), screenMeet), nil

	case meetAccept:
		meeting := m.meet.meeting
		if meeting == nil {
			return m.leaveMeet("that meeting is no longer up", true)
		}
		m.meet.stage = meetSwapping
		return m, meetConfirmCmd(m.ctx, meeting)

	case meetRefuse:
		// Saying so is a courtesy to whoever is on the other end: they
		// see a refusal rather than a connection that died.
		if m.meet.meeting != nil {
			m.meet.meeting.Cancel()
		}
		return m.leaveMeet("the meeting was called off. Nothing was sent.", false)

	case meetLeave:
		return m.leaveMeet("", false)

	default:
		return m, nil
	}
}

// meetStarted is the code being made and the listener being up, or the
// call going out.
func (m model) meetStarted(msg meetUp) (tea.Model, tea.Cmd) {
	if m.screen != screenMeet || m.meet == nil {
		// The person left while the key was being derived. Nothing is on
		// screen to own this, so it goes no further.
		msg.lv.close()
		return m, nil
	}

	m.meet.code, m.meet.until, m.meet.lv = msg.code, msg.until, msg.lv
	if msg.calling {
		m.meet.stage = meetCalling
	} else {
		m.meet.stage = meetWaiting
	}
	return m, nil
}

// meetConfirming is both sides connected and introduced. What is on the
// screen now is a claim, and the next thing that happens is two people
// checking it.
func (m model) meetConfirming(msg meetArrived) (tea.Model, tea.Cmd) {
	if m.screen != screenMeet || m.meet == nil {
		_ = msg.meeting.Close()
		return m, nil
	}

	m.meet.them, m.meet.meeting = msg.them, msg.meeting
	m.meet.stage = meetConfirm

	// From here until somebody presses a key, nothing else is reading the
	// connection. The watcher is what notices the other side leaving.
	return m, meetWatchCmd(m.ctx, msg.meeting)
}

// meetSwapped is both sides confirmed and the addresses across. All that
// is left is for the person to name whoever they just met.
func (m model) meetSwapped(msg meetSwapped) (tea.Model, tea.Cmd) {
	if m.meet == nil {
		return m, nil
	}

	m.meet.addr, m.meet.pubKey = msg.addr, m.meet.them.Key

	// The meeting is over the moment the address is in hand: the tunnel it
	// ran on is derived from the code, so it comes down before anything
	// else happens, including the naming.
	nick := m.meet.them.Nick
	m.meet.done()

	f := newForm("met", field{
		label: "What to call them",
		def:   nick,
		check: checkContactName,
	})
	f.lines = []string{
		"The fingerprints matched, so this is them.",
		"The name is yours alone; they never see it.",
	}
	return m.openForm(formMeetName, f, screenMenu), nil
}

// keepMet writes down whoever was just met.
//
// Unlike a contact added by hand, this one has a key: it was confirmed a
// moment ago by two people reading a fingerprint. So their first call
// arrives under the name given here rather than as a stranger.
func (m model) keepMet(name string) (tea.Model, tea.Cmd) {
	if m.meet == nil || m.meet.addr == "" {
		m.say("there is nobody to save", true)
		return m, nil
	}

	c := contacts.Contact{
		Name:   name,
		Addr:   peer.Clean(m.meet.addr),
		PubKey: m.meet.pubKey,
	}
	m.meet = nil

	if err := m.deps.Book.Add(c); err != nil {
		m.say(err.Error(), true)
		return m, nil
	}
	if err := m.deps.Book.Save(); err != nil {
		m.say("could not save the address book: "+reason(err), true)
		return m, nil
	}

	m.menu = newMenu(m.deps.Book)
	m.screen = screenMenu
	m.say(c.Name+" is in your contacts, and you are in theirs.", false)
	return m, nil
}

// meetGaveUp is a meeting that did not happen, for any of the reasons it
// can not happen.
func (m model) meetGaveUp(msg meetFailed) (tea.Model, tea.Cmd) {
	if m.meet == nil {
		// The screen is already gone, and whoever left it has said why.
		// This is the watcher noticing the connection it was reading has
		// closed, which is a consequence of leaving rather than news.
		return m, nil
	}

	line := reason(msg.err)
	switch {
	case errors.Is(msg.err, session.ErrMeetMismatch):
		// The one failure worth more than a line: they passed the
		// fingerprint and then handed over an address that was not
		// theirs, which is the shape of somebody pretending.
		line = "the address did not belong to the key you confirmed, so nothing was saved. " +
			"Do not try again with that code."
	case errors.Is(msg.err, session.ErrMeetRefused):
		line = reason(msg.err)
	}

	if msg.keepScreen && m.meet != nil {
		m.say(line, true)
		return m, nil
	}
	return m.leaveMeet(line, true)
}

// leaveMeet goes back to the menu, letting go of everything the meeting
// owned on the way. Every exit from the screen is this one.
func (m model) leaveMeet(line string, warn bool) (tea.Model, tea.Cmd) {
	m.meet.done()
	m.meet = nil
	m.screen = screenMenu
	if line != "" {
		m.say(line, warn)
	}
	return m, nil
}

// checkMeetCode is the code field's check, so a mistyped code is caught
// where it was typed rather than after a minute of calling nowhere.
func checkMeetCode(s string) error {
	_, err := peer.CleanMeetCode(s)
	if err != nil {
		return errors.New(reason(err))
	}
	return nil
}

// checkContactName refuses an empty name, which is the one answer the
// address book cannot take.
func checkContactName(s string) error {
	if s == "" {
		return errors.New("they need a name; it is what you will see in the menu")
	}
	return nil
}
