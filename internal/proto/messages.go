package proto

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
)

// Hello introduces a peer. Nick is self-declared and therefore not proof of
// identity: the node key underneath the tunnel is what actually identifies
// the other side.
type Hello struct {
	Nick    string `json:"nick"`
	Version int    `json:"version"`
}

// FileOffer proposes a transfer. Nothing is sent until the receiver replies
// with FileAccept.
type FileOffer struct {
	ID   uint32 `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// FileAccept agrees to receive the offered file.
type FileAccept struct {
	ID uint32 `json:"id"`
}

// FileReject declines the offered file, optionally saying why.
type FileReject struct {
	ID     uint32 `json:"id"`
	Reason string `json:"reason,omitempty"`
}

// FileDone ends a transfer. SHA256 is the hex digest of the whole file, so
// the receiver can check what it assembled.
type FileDone struct {
	ID     uint32 `json:"id"`
	SHA256 string `json:"sha256"`
}

// FileCancel stops a transfer in flight, in either direction: the sender
// giving up on one it is pushing, or the receiver on one it is taking.
type FileCancel struct {
	ID uint32 `json:"id"`
}

// Address is one peer handing the other the address they would need to call
// back. It is a secret and it is given deliberately: nothing sends it but a
// person asking for it to be sent.
type Address struct {
	Addr string `json:"addr"`
}

// Meet introduces a peer at a meeting, where the two sides have never
// exchanged anything but a spoken code.
//
// It carries what Hello carries and the one thing a meeting turns on: the
// sender's permanent public key. That key is not a secret — it names a
// machine without granting access to it — and it is what both sides hash
// into the fingerprint two people then read to each other. The address,
// which is a secret, follows only after both have confirmed.
type Meet struct {
	Nick    string `json:"nick"`
	Key     string `json:"key"`
	Version int    `json:"version"`
}

// DecodeJSON unmarshals a frame's payload into v.
func DecodeJSON(f Frame, v any) error {
	if err := json.Unmarshal(f.Payload, v); err != nil {
		return fmt.Errorf("proto: decoding %s: %w", f.Type, err)
	}
	return nil
}

// DecodeChunk splits a FILE_CHUNK payload back into its id and data. The
// returned slice aliases f.Payload, so copy it if you keep it beyond the
// current loop iteration.
func DecodeChunk(f Frame) (id uint32, data []byte, err error) {
	if len(f.Payload) < 4 {
		return 0, nil, fmt.Errorf("proto: chunk frame of %d bytes is too short", len(f.Payload))
	}
	return binary.BigEndian.Uint32(f.Payload[:4]), f.Payload[4:], nil
}
