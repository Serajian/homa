package ui

import (
	"context"
	"errors"
	"net"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Serajian/homa/internal/peer"
	"github.com/Serajian/homa/internal/session"
)

// A meeting runs in commands, the way a call does, and reports back as
// messages. What it must never do is any of it twice: the identity behind a
// meeting is derived from a code anybody could guess, so the listener comes
// down the moment the meeting ends, whichever way it ends.

// live holds what a meeting in progress owns, so one place can let go of
// all of it.
//
// Only the update goroutine touches it. The goroutine doing the connecting
// never writes here — it reports what it made in a message, and the model
// stores that — because a field written in one goroutine and read in the
// other is a race whatever it points at.
type live struct {
	cancel context.CancelFunc
	l      *peer.Listener   // the side that is waiting; nil on the calling side
	m      *session.Meeting // set from meetArrived, on the update goroutine
}

// close ends a meeting and takes its listener down with it. Safe on a zero
// value and safe twice, because every way out of the screen calls it.
func (lv *live) close() {
	if lv == nil {
		return
	}
	if lv.cancel != nil {
		lv.cancel()
		lv.cancel = nil
	}
	if lv.m != nil {
		_ = lv.m.Close()
		lv.m = nil
	}
	if lv.l != nil {
		_ = lv.l.Close()
		lv.l = nil
	}
}

// meetHost makes a code, starts listening at the address it names, and
// waits for somebody to arrive and introduce themselves.
//
// Deriving the key is deliberately slow — that is what makes a six-digit
// code worth anything — so even making the code happens off the update
// goroutine.
func meetHost(ctx context.Context, deps Deps, send func(tea.Msg)) tea.Cmd {
	return func() tea.Msg {
		code, err := peer.NewMeetCode()
		if err != nil {
			return meetFailed{err: err}
		}

		mctx, cancel := context.WithTimeout(ctx, meetLifetime)

		l, err := peer.MeetListen(code)
		if err != nil {
			cancel()
			return meetFailed{err: err}
		}

		lv := &live{cancel: cancel, l: l}

		// The code goes on the screen now; arriving is what takes time.
		go func() {
			conn, err := l.Accept(mctx)
			if err != nil {
				send(meetFailed{err: meetReason(mctx, err)})
				return
			}

			meetGreet(mctx, conn, deps, send)
		}()

		return meetUp{code: code, until: time.Now().Add(meetLifetime), lv: lv}
	}
}

// meetJoin calls the meeting a code names and introduces us.
func meetJoin(ctx context.Context, deps Deps, send func(tea.Msg), code string) tea.Cmd {
	return func() tea.Msg {
		clean, err := peer.CleanMeetCode(code)
		if err != nil {
			return meetFailed{err: err, keepScreen: true}
		}

		mctx, cancel := context.WithTimeout(ctx, meetDialTimeout)
		lv := &live{cancel: cancel}

		go func() {
			conn, derr := peer.MeetDial(mctx, clean)
			if derr != nil {
				send(meetFailed{err: meetReason(mctx, errNobodyThere)})
				return
			}

			meetGreet(mctx, conn, deps, send)
		}()

		return meetUp{code: clean, calling: true, lv: lv}
	}
}

// meetGreet introduces both sides over a connection that has just come up, and
// hands the meeting to the model. It runs on the connecting goroutine and
// writes nothing the model can see except the message at the end.
func meetGreet(ctx context.Context, conn net.Conn, deps Deps, send func(tea.Msg)) {
	m := session.NewMeeting(conn, meetMe(deps))

	them, err := m.Greet(ctx)
	if err != nil {
		_ = m.Close()
		send(meetFailed{err: meetReason(ctx, err)})
		return
	}
	send(meetArrived{them: them, meeting: m})
}

// meetWatchCmd starts the watcher and waits for it, so a far side that
// leaves while two people are comparing a fingerprint is reported instead
// of waited on.
//
// It returns nothing when the far side confirms first: that is not an
// event for the screen, which is still waiting for its own person. Only
// the meeting ending is.
func meetWatchCmd(ctx context.Context, m *session.Meeting) tea.Cmd {
	return func() tea.Msg {
		m.Watch(ctx)
		<-m.Watched()
		if err := m.Err(); err != nil {
			return meetFailed{err: meetReason(ctx, err)}
		}
		return nil
	}
}

// meetConfirmCmd says yes to the fingerprint and swaps addresses.
func meetConfirmCmd(ctx context.Context, m *session.Meeting) tea.Cmd {
	return func() tea.Msg {
		sctx, cancel := context.WithTimeout(ctx, meetSwapTimeout)
		defer cancel()

		addr, err := m.Confirm(sctx)
		if err != nil {
			return meetFailed{err: meetReason(sctx, err)}
		}
		return meetSwapped{addr: addr}
	}
}

// meetMe is what this machine tells the far side about itself. The address
// is in here before anybody has confirmed anything, and session.Meeting is
// what holds it back until they have.
func meetMe(deps Deps) session.Me {
	me := session.Me{
		Nick:  deps.Cfg.Nick,
		KeyOf: peer.AddrKey,
	}
	if deps.ID != nil {
		me.Key = deps.ID.PublicKey()
	}
	if deps.Listener != nil {
		me.Addr = deps.Listener.Addr()
	}
	return me
}

// errNobodyThere is what a failed dial means in practice. A meeting
// address with nobody at it cannot refuse a connection — there is nothing
// there to refuse — so the attempt runs out of time instead, and saying
// "timed out" would send somebody looking for a network problem they do
// not have.
var errNobodyThere = errors.New("nobody is waiting at that code")

// meetReason turns what went wrong into what to tell the person. A context
// that ran out is the usual case and has a better sentence than the error
// underneath it.
func meetReason(ctx context.Context, err error) error {
	if ctx.Err() != nil && !errors.Is(err, session.ErrMeetMismatch) {
		return errMeetExpired
	}
	return err
}

// errMeetExpired is a code that ran out, on either side.
var errMeetExpired = errors.New("the code ran out before anybody arrived")

// meetTick keeps the countdown on the waiting screen honest. One a second,
// for as long as the screen is up.
func meetTick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return meetTicked(t) })
}
