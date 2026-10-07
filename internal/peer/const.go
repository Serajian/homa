package peer

import (
	"net/netip"
	"time"

	"tailscale.com/tailcfg"
)

// Port is the TCP port homa speaks on inside the tunnel. It is part of the
// protocol, not a setting: both peers must agree on it. Being inside the
// tunnel, it collides with nothing on the host.
const Port uint16 = 7777

// File layout of the config directory.
const (
	keyFile = "key.json"
)

// regionPickTimeout bounds the one-time latency probe across DERP relays.
// It runs once, on first launch, so a generous bound is fine.
const regionPickTimeout = 30 * time.Second

// addrKeyBytes is how much of a peer's key its tunnel address carries.
//
// tailcat addresses run fd7a:115c:a1e0 followed by the start of the key, so
// ten of the sixteen bytes are the key's own. Measured rather than assumed:
// a contact stored as
//
//	nodekey:cbbc522530057d33c1bf5de665b8be09690c90af37d8a19d1919e59a096ebd06
//
// called in from
//
//	fd7a:115c:a1e0:cbbc:5225:3005:7d33:c1bf
const addrKeyBytes = 10

// keyMark is the marker a tailscale key string carries. RemoteKey returns
// keys wearing it, so a prefix built here has to wear it too or nothing
// would ever compare equal.
const keyMark = "nodekey:"

// addrPrefix is the range tailcat hands its tunnel addresses out of.
var addrPrefix = netip.MustParsePrefix("fd7a:115c:a1e0::/48")

// relayNameTimeout bounds the lookup of a relay region's name. The DERP
// map is in the transport's process cache after start, so this is a cache
// read; the bound is short because a stale cache must not stall a screen,
// and the transport falls back to the stored map when a revalidation runs
// out of time.
const relayNameTimeout = 500 * time.Millisecond

// statusTimeout bounds a look at the connection's path or the relay's name:
// a ping through the relay, or a DERP map read from cache. A person is
// waiting on a screen for the answer.
const statusTimeout = 3 * time.Second

// A meeting is how two people who have no way to send each other an address
// add one another: they agree on a short code out loud, and both machines
// derive the same temporary identity from it. The constants below are all
// part of that agreement, so both sides must compute them identically.
const (
	// MeetCodeDigits is how long a meeting code is. Six digits is a
	// million codes: short enough to read out over a phone, and long
	// enough that the whole space cannot be swept inside the few minutes
	// a code lives. It is not a secret and gives no privacy on its own —
	// the fingerprint check is what makes a meeting safe. See
	// docs/decisions.md.
	MeetCodeDigits = 6

	// meetSalt separates meeting keys from every other use of a code.
	// It is public and fixed: both sides derive from it without talking.
	meetSalt = "github.com/Serajian/homa meeting v1"

	// meetIters is the PBKDF2 work factor. A code has about twenty bits
	// in it, so the derivation is made deliberately slow: the honest side
	// pays it once, while somebody sweeping the whole space pays it a
	// million times. Measured at roughly a tenth of a second, which is
	// invisible to a person waiting for a relay anyway.
	meetIters = 600_000

	// meetSecretLen is 32 bytes for the node key and 32 for the
	// pre-shared key, derived in one pass.
	meetSecretLen = 64
)

// meetRegion is the relay a meeting goes through. Both sides have to pick
// the same one from the code alone, so it cannot be measured for latency
// the way a real identity's region is: a difference of one would leave the
// two sides waiting at different relays. Frankfurt is the middle of the
// four regions tailcat offers, and a meeting is a few hundred bytes over a
// few seconds, so its latency is never felt.
const meetRegion tailcfg.DERPRegionID = 303
