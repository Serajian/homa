package session

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Addresses in these tests are not real ones: this package does not know
// what an address looks like, and a meeting is told how to read one. So an
// address here is the word addr, a dash and the owner's key, and keyOf is
// what reads it back.
func meetAddrFor(key string) string {
	return "addr-" + strings.TrimPrefix(key, "nodekey:")
}

// keyOf is what peer.AddrKey is in production: it reads the key out of an
// address and names it the way a key is named, with the prefix.
func keyOf(addr string) (string, error) {
	hex, ok := strings.CutPrefix(addr, "addr-")
	if !ok || hex == "" {
		return "", errors.New("not an address")
	}
	return "nodekey:" + hex, nil
}

func meetPair(t *testing.T, aKey, bKey string) (a, b *Meeting) {
	t.Helper()

	ca, cb := connPair(t)
	a = NewMeeting(ca, Me{Nick: "alice", Key: aKey, Addr: meetAddrFor(aKey), KeyOf: keyOf})
	b = NewMeeting(cb, Me{Nick: "bob", Key: bKey, Addr: meetAddrFor(bKey), KeyOf: keyOf})
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})
	return a, b
}

// greetBoth runs the introduction from both ends at once, which is how it
// runs in production: each side writes before either reads.
func greetBoth(t *testing.T, a, b *Meeting) (aSaw, bSaw Them) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	type result struct {
		them Them
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		them, err := b.Greet(ctx)
		ch <- result{them, err}
	}()

	aSaw, err := a.Greet(ctx)
	if err != nil {
		t.Fatalf("alice greeting: %v", err)
	}
	r := <-ch
	if r.err != nil {
		t.Fatalf("bob greeting: %v", r.err)
	}
	return aSaw, r.them
}

func TestMeetingExchangesAddresses(t *testing.T) {
	a, b := meetPair(t, "nodekey:aaaa", "nodekey:bbbb")
	aSaw, bSaw := greetBoth(t, a, b)

	// The fingerprint is the point: both sides must have computed the
	// same string from the two keys, without agreeing on who is who.
	if aSaw.Fingerprint != bSaw.Fingerprint {
		t.Fatalf("the two sides computed different fingerprints: %q and %q",
			aSaw.Fingerprint, bSaw.Fingerprint)
	}
	if aSaw.Nick != "bob" || bSaw.Nick != "alice" {
		t.Errorf("names crossed over: alice saw %q, bob saw %q", aSaw.Nick, bSaw.Nick)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	type result struct {
		addr string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		addr, err := b.Confirm(ctx)
		ch <- result{addr, err}
	}()

	gotA, err := a.Confirm(ctx)
	if err != nil {
		t.Fatalf("alice confirming: %v", err)
	}
	r := <-ch
	if r.err != nil {
		t.Fatalf("bob confirming: %v", r.err)
	}

	if want := meetAddrFor("nodekey:bbbb"); gotA != want {
		t.Errorf("alice got address %q, want %q", gotA, want)
	}
	if want := meetAddrFor("nodekey:aaaa"); r.addr != want {
		t.Errorf("bob got address %q, want %q", r.addr, want)
	}
}

// TestMeetingRefusesAForeignAddress is the check that closes the gap the
// fingerprint alone leaves: somebody who knows a third party's key can
// introduce themselves with it and pass the comparison, so the address that
// follows has to belong to that key.
func TestMeetingRefusesAForeignAddress(t *testing.T) {
	ca, cb := connPair(t)

	victim := NewMeeting(ca, Me{
		Nick: "alice", Key: "nodekey:aaaa",
		Addr: meetAddrFor("nodekey:aaaa"), KeyOf: keyOf,
	})
	// The impostor claims the key of somebody alice trusts, and hands
	// over an address of its own.
	impostor := NewMeeting(cb, Me{
		Nick: "bob", Key: "nodekey:bbbb",
		Addr: meetAddrFor("nodekey:cccc"), KeyOf: keyOf,
	})
	t.Cleanup(func() {
		_ = victim.Close()
		_ = impostor.Close()
	})

	greetBoth(t, victim, impostor)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	go func() { _, _ = impostor.Confirm(ctx) }()

	_, err := victim.Confirm(ctx)
	if !errors.Is(err, ErrMeetMismatch) {
		t.Fatalf("victim accepted an address belonging to another key: err = %v", err)
	}
}

func TestMeetingRefusedByFarSide(t *testing.T) {
	a, b := meetPair(t, "nodekey:aaaa", "nodekey:bbbb")
	greetBoth(t, a, b)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	// Bob reads the fingerprint, does not like it, and says so.
	b.Cancel()

	_, err := a.Confirm(ctx)
	if !errors.Is(err, ErrMeetRefused) {
		t.Fatalf("a refused meeting did not report as refused: %v", err)
	}
	if !strings.Contains(err.Error(), "said no") {
		t.Errorf("error does not say the far side refused: %v", err)
	}
}

func TestMeetingRefusesItsOwnKey(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	ca, cb := connPair(t)
	same := Me{Nick: "me", Key: "nodekey:aaaa", Addr: meetAddrFor("nodekey:aaaa"), KeyOf: keyOf}
	a := NewMeeting(ca, same)
	b := NewMeeting(cb, same)
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})

	go func() { _, _ = b.Greet(ctx) }()

	if _, err := a.Greet(ctx); err == nil {
		t.Fatal("a meeting with itself was allowed")
	} else if !strings.Contains(err.Error(), "own key") {
		t.Errorf("error does not say what was wrong: %v", err)
	}
}

func TestMeetingConfirmNeedsAGreeting(t *testing.T) {
	a, _ := meetPair(t, "nodekey:aaaa", "nodekey:bbbb")
	if _, err := a.Confirm(t.Context()); err == nil {
		t.Fatal("confirmed a meeting that was never greeted")
	}
}

func TestMeetingConfirmNeedsAKeyReader(t *testing.T) {
	ca, cb := connPair(t)
	a := NewMeeting(ca, Me{Nick: "alice", Key: "nodekey:aaaa", Addr: meetAddrFor("nodekey:aaaa")})
	b := NewMeeting(
		cb,
		Me{Nick: "bob", Key: "nodekey:bbbb", Addr: meetAddrFor("nodekey:bbbb"), KeyOf: keyOf},
	)
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})

	greetBoth(t, a, b)

	if _, err := a.Confirm(t.Context()); err == nil {
		t.Fatal("a meeting with no way to check an address went ahead")
	}
}

func TestMeetFingerprintShape(t *testing.T) {
	fp := meetFingerprint("nodekey:aaaa", "nodekey:bbbb")

	if want := meetFingerprintLen + meetFingerprintLen/2 - 1; len(fp) != want {
		t.Errorf("fingerprint %q is %d characters, want %d", fp, len(fp), want)
	}
	for i, r := range fp {
		if i%3 == 2 {
			if r != '-' {
				t.Errorf("fingerprint %q has %q where a dash belongs", fp, r)
			}
			continue
		}
		if !strings.ContainsRune(meetAlphabet, r) {
			t.Errorf("fingerprint %q contains %q, which is not in the alphabet", fp, r)
		}
	}
}

func TestMeetFingerprintIgnoresOrder(t *testing.T) {
	one := meetFingerprint("nodekey:aaaa", "nodekey:bbbb")
	two := meetFingerprint("nodekey:bbbb", "nodekey:aaaa")
	if one != two {
		t.Errorf("fingerprint depends on which side computes it: %q and %q", one, two)
	}
}

func TestMeetFingerprintChangesWithTheKey(t *testing.T) {
	one := meetFingerprint("nodekey:aaaa", "nodekey:bbbb")
	two := meetFingerprint("nodekey:aaaa", "nodekey:bbbc")
	if one == two {
		t.Error("two different keys gave the same fingerprint")
	}
}

// TestMeetingWatchNoticesTheFarSideLeaving is the gap between the
// introduction and a keypress: two people are reading a fingerprint to
// each other, nothing is reading the connection, and one of them walks
// away. Without the watcher the other waits at a screen that never
// changes, which is what a live run showed.
func TestMeetingWatchNoticesTheFarSideLeaving(t *testing.T) {
	a, b := meetPair(t, "nodekey:aaaa", "nodekey:bbbb")
	greetBoth(t, a, b)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	a.Watch(ctx)

	// Nobody has pressed anything on alice's side. Bob says no.
	b.Cancel()

	select {
	case <-a.Watched():
		if err := a.Err(); !errors.Is(err, ErrMeetRefused) {
			t.Fatalf("the watcher reported %v, want a refusal", err)
		}
	case <-ctx.Done():
		t.Fatal("the watcher never noticed the far side leaving")
	}
}

// And with a watcher up, Confirm must take its answer rather than read the
// connection itself: two readers on one connection is a race.
func TestMeetingConfirmUsesTheWatcher(t *testing.T) {
	a, b := meetPair(t, "nodekey:aaaa", "nodekey:bbbb")
	greetBoth(t, a, b)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	a.Watch(ctx)
	b.Watch(ctx)

	type result struct {
		addr string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		addr, err := b.Confirm(ctx)
		ch <- result{addr, err}
	}()

	gotA, err := a.Confirm(ctx)
	if err != nil {
		t.Fatalf("alice confirming with a watcher up: %v", err)
	}
	r := <-ch
	if r.err != nil {
		t.Fatalf("bob confirming with a watcher up: %v", r.err)
	}
	if want := meetAddrFor("nodekey:bbbb"); gotA != want {
		t.Errorf("alice got %q, want %q", gotA, want)
	}
	if want := meetAddrFor("nodekey:aaaa"); r.addr != want {
		t.Errorf("bob got %q, want %q", r.addr, want)
	}
}

// Watch twice must not start two readers.
func TestMeetingWatchIsIdempotent(t *testing.T) {
	a, b := meetPair(t, "nodekey:aaaa", "nodekey:bbbb")
	greetBoth(t, a, b)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	a.Watch(ctx)
	first := a.Watched()
	a.Watch(ctx)
	if a.Watched() != first {
		t.Error("a second Watch started a second watcher")
	}
}
