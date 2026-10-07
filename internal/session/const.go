package session

import "time"

// handshakeTimeout bounds the opening exchange. A peer that connects and
// then says nothing must not hold a slot forever.
const handshakeTimeout = 15 * time.Second

// MaxTextLen bounds one chat message. Long enough for a paragraph, short
// enough that nobody can flood a terminal with a single line.
const MaxTextLen = 4096

// MaxAddrLen bounds an address arriving from a peer. A homa address runs to
// a couple of hundred characters; this leaves room for a longer one, made by
// a peer that embeds its whole relay, and refuses anything that is not an
// address at all.
const MaxAddrLen = 1024

// MaxKeyLen bounds a public key arriving from a peer. A node key is the
// word nodekey, a colon and 64 hex characters, so this is generous room
// around 72.
const MaxKeyLen = 128

// MaxNickLen bounds how much of a peer's announced name we will display.
const MaxNickLen = 32

// offerTimeout is how long a sender waits for the other person to answer a
// file offer. Generous, because answering means a human noticing a prompt.
const offerTimeout = 5 * time.Minute

// MaxFileNameLen bounds a received file name. Most filesystems stop at 255
// bytes for one path element.
const MaxFileNameLen = 200

// byeLinger bounds how long Close waits, after sending its goodbye, for
// the far side to close first. The goodbye is a frame in a tunnel run by
// tailcat's own goroutines, and closing the connection the instant it was
// written could drop it unsent; a peer that never hears it has no
// connection to see break, only a tunnel that has gone quiet, and shows the
// conversation open for minutes. The far side closes as soon as it reads
// the goodbye, so the wait usually ends in milliseconds; the bound is for a
// peer that does not.
const byeLinger = 500 * time.Millisecond

// A meeting's fingerprint is the string two people read to each other to
// find out whether they are talking to one another or to a stranger who
// guessed the code. These three decide what it looks like, and both sides
// have to agree on all of them.
const (
	// meetFingerprintSalt keeps the fingerprint from being a hash of
	// anything else in homa.
	meetFingerprintSalt = "github.com/Serajian/homa meeting fingerprint v1"

	// meetFingerprintLen is how many symbols the fingerprint has. Six
	// from a 32-symbol alphabet is thirty bits, so somebody trying to
	// make a different pair of keys produce the same string has about one
	// chance in a billion.
	meetFingerprintLen = 6

	// meetAlphabet leaves out the characters that get misheard or
	// misread: no I or L against 1, no O against 0, and no U, so no group
	// of letters spells a word somebody would repeat as a word.
	meetAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)
