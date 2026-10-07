package session

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/Serajian/homa/internal/proto"
)

// A meeting is the short, linear conversation two strangers have at an
// address derived from a spoken code. It is not a Session: there is no chat,
// no file transfer and no read loop, only four steps in a fixed order, and
// every one of them can end the meeting.
//
//	1. both sides send MEET: nick, permanent public key, version
//	2. both compute the same fingerprint from the two keys
//	3. two people read the fingerprint to each other and confirm; MEET_OK
//	4. both send ADDRESS, and each checks the address against the key
//	   that was confirmed in step 3
//
// What makes this safe is not the code, which anybody could guess, but
// step 3 — and step 4, which stops somebody who knew a third party's key
// from passing step 3 and then handing over an address of their own.

// ErrMeetRefused is returned when the far side says the fingerprint did not
// match, or leaves before confirming.
var ErrMeetRefused = errors.New("session: the meeting was not confirmed")

// ErrMeetMismatch is returned when the address a peer sent does not belong
// to the key they introduced themselves with. It means the fingerprint two
// people compared was not a fingerprint of what actually arrived, so the
// meeting is worthless whatever they agreed.
var ErrMeetMismatch = errors.New(
	"session: the address does not belong to the key that was confirmed",
)

// Me is what this machine tells a meeting about itself: the name to show,
// the permanent public key, which is not a secret, and the address, which
// is and is sent only after both sides have confirmed.
type Me struct {
	Nick string
	Key  string
	Addr string

	// KeyOf returns the public key an address belongs to. A meeting has
	// to check the address it receives against the key it confirmed, and
	// this package does not know what an address looks like — that is
	// decided above it, deliberately. peer.AddrKey is what this is in
	// homa. It is required: a meeting with no way to make the check
	// refuses rather than skipping it.
	KeyOf func(addr string) (string, error)
}

// Them is what a meeting learned about the far side before anybody decided
// to trust it. Every field is self-declared except Fingerprint, which is
// computed here from both keys and is the same string on both sides.
type Them struct {
	Nick        string
	Key         string
	Fingerprint string
	Version     int
}

// Meeting is one meeting in progress. It is used once, in order, by one
// goroutine, except for the watcher Watch starts.
type Meeting struct {
	conn net.Conn
	c    *proto.Conn
	me   Me
	them Them

	// watched is closed by the watcher when it has read the far side's
	// answer, and watchErr holds what that answer was. Written once
	// before the close and read only after it, so closing the channel is
	// all the synchronization either needs.
	watched  chan struct{}
	watchErr error
}

// NewMeeting wraps a connection made at a meeting address. The caller owns
// conn and must Close the Meeting.
func NewMeeting(conn net.Conn, me Me) *Meeting {
	return &Meeting{conn: conn, c: proto.NewConn(conn), me: me}
}

// Greet exchanges introductions and returns what the far side said about
// itself, with the fingerprint both sides now have to compare.
//
// Nothing here is trusted. The nick is whatever they typed, the key is
// whatever they claim, and the fingerprint's whole purpose is to let two
// people find out whether the claim is the one they expect.
func (m *Meeting) Greet(ctx context.Context) (Them, error) {
	stop := context.AfterFunc(ctx, func() {
		lg.Debug("giving up on a meeting introduction")
		_ = m.conn.Close()
	})
	defer stop()

	if err := m.c.WriteJSON(proto.TypeMeet, proto.Meet{
		Nick:    m.me.Nick,
		Key:     m.me.Key,
		Version: proto.Version,
	}); err != nil {
		return Them{}, fmt.Errorf("session: introducing ourselves at the meeting: %w", err)
	}

	f, err := m.read(ctx, proto.TypeMeet)
	if err != nil {
		return Them{}, err
	}

	var in proto.Meet
	if err := proto.DecodeJSON(f, &in); err != nil {
		return Them{}, err
	}

	// Both keys go through the same sanitizer before anything compares or
	// hashes them. Ours is already clean; running it anyway is what keeps
	// the fingerprint symmetric, which is the whole point of it.
	mine := sanitizeKey(m.me.Key)
	key := sanitizeKey(in.Key)
	if key == "" {
		return Them{}, errors.New("session: the other side introduced itself without a key")
	}
	if key == mine {
		// Both sides deriving one identity from the code is expected; both
		// presenting one permanent key is not. It means we are talking to
		// ourselves, which is what a code typed into the wrong window does.
		return Them{}, errors.New(
			"session: that is this machine's own key; the meeting needs two machines",
		)
	}

	m.them = Them{
		Nick:        sanitizeNick(in.Nick),
		Key:         key,
		Version:     in.Version,
		Fingerprint: meetFingerprint(mine, key),
	}

	lg.Info("met somebody at a meeting", "version", in.Version)
	return m.them, nil
}

// Confirm says the fingerprint matched here, waits for the far side to say
// the same, and then swaps addresses. It returns the address they gave.
//
// The address is checked against the key confirmed a moment ago, and a
// mismatch is refused rather than reported as a detail: it is the one case
// where two people can have agreed on a fingerprint and still be wrong
// about who they are talking to.
func (m *Meeting) Confirm(ctx context.Context) (string, error) {
	if m.them.Key == "" {
		return "", errors.New("session: confirming a meeting that has not been greeted")
	}
	if m.me.KeyOf == nil {
		return "", errors.New("session: a meeting with no way to check an address against a key")
	}

	stop := context.AfterFunc(ctx, func() {
		lg.Debug("giving up on a meeting confirmation")
		_ = m.conn.Close()
	})
	defer stop()

	if err := m.c.Write(proto.TypeMeetOK, nil); err != nil {
		return "", fmt.Errorf("session: confirming the meeting: %w", err)
	}

	// Whoever is reading the connection is the only one that may. With a
	// watcher up, its answer is the answer; without one, read it here.
	if m.watched != nil {
		select {
		case <-m.watched:
			if m.watchErr != nil {
				return "", m.watchErr
			}
		case <-ctx.Done():
			return "", fmt.Errorf("%w: it ran out of time", ErrMeetRefused)
		}
	} else if _, err := m.read(ctx, proto.TypeMeetOK); err != nil {
		return "", err
	}

	// Only now, with both sides confirmed, does the secret move.
	if err := m.c.WriteJSON(proto.TypeAddress, proto.Address{Addr: m.me.Addr}); err != nil {
		return "", fmt.Errorf("session: handing over the address: %w", err)
	}

	f, err := m.read(ctx, proto.TypeAddress)
	if err != nil {
		return "", err
	}

	var in proto.Address
	if derr := proto.DecodeJSON(f, &in); derr != nil {
		return "", derr
	}

	addr := sanitizeAddr(in.Addr)
	owner, err := m.me.KeyOf(addr)
	if err != nil {
		return "", fmt.Errorf("session: the address from the meeting: %w", err)
	}
	if sanitizeKey(owner) != m.them.Key {
		lg.Warn("a meeting address belonged to a different key than the one confirmed")
		return "", ErrMeetMismatch
	}

	lg.Info("a meeting finished and an address was exchanged")
	return addr, nil
}

// Watch starts reading in the background, for the gap between the
// introduction and somebody pressing a key.
//
// Without it that gap is deaf. Two people are reading a fingerprint to
// each other, nothing on either side is reading the connection, and a far
// side that walks away says so into a socket nobody is listening to — the
// other person waits at a screen that will never change. This reads the
// one frame that can arrive in that gap, so leaving is noticed at once.
//
// It is optional and at most one watcher runs: Confirm reads for itself
// when nothing is watching, which is what the unit tests do. Call it once,
// after Greet, with a context that lives as long as the screen.
func (m *Meeting) Watch(ctx context.Context) {
	if m.watched != nil {
		return
	}
	m.watched = make(chan struct{})

	go func() {
		defer close(m.watched)
		if _, err := m.read(ctx, proto.TypeMeetOK); err != nil {
			m.watchErr = err
		}
	}()
}

// Watched reports when the watcher has an answer, for a caller that wants
// to act on the far side leaving rather than wait for a keypress. The
// error is Err, read after this closes.
func (m *Meeting) Watched() <-chan struct{} { return m.watched }

// Err is what the watcher found: nil when the far side confirmed, and why
// the meeting ended otherwise. Only meaningful once Watched has closed.
func (m *Meeting) Err() error { return m.watchErr }

// Cancel tells the far side the meeting is off, so they see a refusal
// rather than a connection that died. Failing to say so changes nothing
// here, which is why the error is only logged.
func (m *Meeting) Cancel() {
	if err := m.c.WriteBye(); err != nil {
		lg.Debug("could not say the meeting was off", "err", err)
	}
}

// Close ends the meeting and the connection under it.
func (m *Meeting) Close() error { return m.conn.Close() }

// read waits for one frame of the type the next step needs.
//
// A goodbye is the far side refusing, and anything else is a peer sending
// something that has no meaning at this point in a meeting: the rule
// everywhere else in homa is to ignore what is not understood, and a
// meeting is four steps long, so ignoring keeps it from being derailed by
// a frame that arrives late.
func (m *Meeting) read(ctx context.Context, want proto.Type) (proto.Frame, error) {
	for {
		f, err := m.c.Read()
		if err != nil {
			if ctx.Err() != nil {
				return proto.Frame{}, fmt.Errorf("%w: it ran out of time", ErrMeetRefused)
			}
			return proto.Frame{}, fmt.Errorf("%w: they left", ErrMeetRefused)
		}

		switch f.Type {
		case want:
			return f, nil
		case proto.TypeBye:
			return proto.Frame{}, fmt.Errorf("%w: they said no", ErrMeetRefused)
		default:
			lg.Debug("ignoring a frame that has no place in a meeting",
				"type", f.Type, "waiting_for", want)
		}
	}
}

// meetFingerprint is the string two people read to each other.
//
// Both keys go in, sorted, so the two sides compute the same string without
// having to agree on who is who. The alphabet leaves out the characters
// that get misheard and misread — no I, L, O or U, so nothing is confused
// with 1 or 0 and no group of letters spells anything. Six symbols is
// thirty bits: a wrong guess has about one chance in a billion of matching,
// and that is the number the whole feature's safety rests on.
func meetFingerprint(a, b string) string {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a > b {
		a, b = b, a
	}

	sum := sha256.Sum256([]byte(meetFingerprintSalt + a + "\n" + b))

	var out []byte
	for i := range meetFingerprintLen {
		if i > 0 && i%2 == 0 {
			out = append(out, '-')
		}
		out = append(out, meetAlphabet[int(sum[i])%len(meetAlphabet)])
	}
	return string(out)
}
