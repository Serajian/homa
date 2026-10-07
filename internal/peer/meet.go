package peer

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"

	"github.com/tailscale/tailcat"
	go4mem "go4.org/mem"
	"tailscale.com/types/key"
)

// A meeting solves the one problem an address cannot: two people with
// nothing but a terminal each, no way to send each other a couple of
// hundred characters, and no server of ours to meet at.
//
// The trick is that an address is a pure function of a private key. Both
// sides stretch the same spoken code into the same key, so both compute the
// same address without exchanging anything. One side listens there, the
// other calls, and they meet at a relay that was already in use.
//
// What the code is not is a secret. A million codes is nothing to a machine,
// so a meeting proves only that whoever turned up knew the code. Who they
// are is settled afterwards, by two people reading a fingerprint to each
// other; until that passes, no address is sent. See docs/decisions.md.

// ErrMeetCode is returned for anything that is not a meeting code. The UI
// shows the wrapped message, so it is written for a person.
var ErrMeetCode = errors.New("peer: that is not a meeting code")

// NewMeetCode returns a fresh code: MeetCodeDigits uniformly random digits.
// Leading zeros are kept, so every code in the space can come up and the
// length is always the same thing to read out.
func NewMeetCode() (string, error) {
	space := big.NewInt(1)
	space.Exp(big.NewInt(10), big.NewInt(MeetCodeDigits), nil)

	n, err := rand.Int(rand.Reader, space)
	if err != nil {
		return "", fmt.Errorf("peer: making a meeting code: %w", err)
	}
	return fmt.Sprintf("%0*d", MeetCodeDigits, n), nil
}

// FormatMeetCode splits a code down the middle for reading aloud. Digits in
// two groups are read back correctly far more often than six in a row.
func FormatMeetCode(code string) string {
	if len(code) != MeetCodeDigits {
		return code
	}
	h := MeetCodeDigits / 2
	return code[:h] + " " + code[h:]
}

// CleanMeetCode takes what a person typed and returns the digits. A code
// gets said out loud and written down, so it arrives with spaces, dashes or
// a stray dot in it; none of those can be part of a code, so all of them go.
func CleanMeetCode(s string) (string, error) {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.' || r == '\t' || r == '_':
			// What a person puts between groups of digits.
		default:
			return "", fmt.Errorf("%w: it is %d digits, and %q is not a digit",
				ErrMeetCode, MeetCodeDigits, r)
		}
	}

	code := b.String()
	if len(code) != MeetCodeDigits {
		return "", fmt.Errorf("%w: it is %d digits, and that is %d",
			ErrMeetCode, MeetCodeDigits, len(code))
	}
	return code, nil
}

// meetKey stretches a code into the temporary identity it names.
//
// Everything here is part of the agreement between the two sides: the salt,
// the work factor, how the derived bytes are split, and the relay region.
// Change any of it and two homas of different versions will compute
// different addresses from the same code and never find each other.
func meetKey(code string) (*Identity, error) {
	code, err := CleanMeetCode(code)
	if err != nil {
		return nil, err
	}

	secret, err := pbkdf2.Key(sha256.New, code, []byte(meetSalt), meetIters, meetSecretLen)
	if err != nil {
		return nil, fmt.Errorf("peer: deriving the meeting key: %w", err)
	}

	raw := secret[:32]

	// Clamp the Curve25519 scalar. WireGuard clamps for itself, but the
	// same key is used for DERP, which does not — key.NewNode clamps for
	// exactly this reason and key.NodePrivateFromRaw32 does not clamp at
	// all. Without this a meeting would work on a direct path and fail
	// through a relay, which is the path every meeting starts on.
	raw[0] &= 248
	raw[31] &= 127
	raw[31] |= 64

	// Parsed from hex rather than taken raw: NodePrivateFromRaw32 is
	// deprecated for new uses, and this is the untyped door tailscale
	// leaves open. The bytes are the same either way.
	priv, err := key.ParseNodePrivateUntyped(go4mem.B([]byte(hex.EncodeToString(raw))))
	if err != nil {
		return nil, fmt.Errorf("peer: deriving the meeting key: %w", err)
	}

	pk := &tailcat.PrivateKey{Private: priv}
	pk.Public.ServerPublic = tailcat.NodePublic{NodePublic: pk.Private.Public()}
	pk.Public.ServerDiscoPublic = tailcat.DiscoPublicForNode(pk.Private)
	pk.Public.RegionID = meetRegion

	// The pre-shared key is the other half of the derived bytes. It is
	// what stops the relay operator joining the tunnel; derived rather
	// than random, because the calling side has to know it too.
	if err := pk.Public.PresharedKey.UnmarshalBinary(secret[32:]); err != nil {
		return nil, fmt.Errorf("peer: deriving the meeting key: %w", err)
	}

	return &Identity{pk: pk}, nil
}

// MeetAddr is the address a code names. Both sides compute it; it is
// exported for the tests that check they agree.
func MeetAddr(code string) (string, error) {
	id, err := meetKey(code)
	if err != nil {
		return "", err
	}
	return string(id.pk.Public.Addr()), nil
}

// MeetListen waits at the address the code names, so somebody who was told
// the code can call in.
//
// The returned Listener is a second tunnel, alongside the one homa listens
// on normally, and it is closed the moment the meeting ends: the identity
// is derived from a code anybody could guess, so it must not outlive the
// few minutes a person is waiting.
func MeetListen(code string) (*Listener, error) {
	id, err := meetKey(code)
	if err != nil {
		return nil, err
	}

	lg.Info("listening for a meeting", "region", meetRegion)
	return Listen(id)
}

// MeetDial calls the address the code names.
//
// It presents no identity of ours at all. Two reasons, both load-bearing:
// the derived key belongs to both sides, and WireGuard cannot hand-shake
// with itself; and this machine's permanent key has no business being shown
// to whoever happened to guess the code. tailcat invents a throwaway key
// for the call, and it is gone when the connection closes.
func MeetDial(ctx context.Context, code string) (net.Conn, error) {
	addr, err := MeetAddr(code)
	if err != nil {
		return nil, err
	}

	lg.Info("calling a meeting", "region", meetRegion)
	return dial(ctx, key.NodePrivate{}, addr)
}
