// Package testutil provides test doubles shared by the unit tests.
package testutil

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/zombocoder/go-freebsd-relay/internal/imsg"
	"github.com/zombocoder/go-freebsd-relay/internal/wire"
)

// FakeDecoder implements wire.Decoder over JSON-encoded wire types, so
// protocol logic can be tested on any OS without relayd's C layouts.
type FakeDecoder struct {
	mono atomic.Int64
}

// SetMono sets the value MonoNow returns.
func (d *FakeDecoder) SetMono(v time.Duration) { d.mono.Store(int64(v)) }

func decode[T any](b []byte) (T, error) {
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return v, fmt.Errorf("%w: %v", wire.ErrSize, err)
	}
	return v, nil
}

// Host implements wire.Decoder.
func (d *FakeDecoder) Host(b []byte) (wire.Host, error) { return decode[wire.Host](b) }

// Table implements wire.Decoder.
func (d *FakeDecoder) Table(b []byte) (wire.Table, error) { return decode[wire.Table](b) }

// Rdr implements wire.Decoder.
func (d *FakeDecoder) Rdr(b []byte) (wire.Rdr, error) { return decode[wire.Rdr](b) }

// Relay implements wire.Decoder.
func (d *FakeDecoder) Relay(b []byte) (wire.Relay, error) { return decode[wire.Relay](b) }

// Stats implements wire.Decoder.
func (d *FakeDecoder) Stats(b []byte) (wire.Stats, error) { return decode[wire.Stats](b) }

// RelayStats implements wire.Decoder.
func (d *FakeDecoder) RelayStats(b []byte) ([]wire.Stats, error) { return decode[[]wire.Stats](b) }

// Session implements wire.Decoder.
func (d *FakeDecoder) Session(b []byte) (wire.Session, error) { return decode[wire.Session](b) }

// EncodeCtlID implements wire.Decoder: the ID in the first four bytes.
func (d *FakeDecoder) EncodeCtlID(id uint32) []byte {
	b := make([]byte, wire.SizeCtlID)
	binary.NativeEndian.PutUint32(b, id)
	return b
}

// CtlID extracts the ID from an EncodeCtlID payload.
func CtlID(b []byte) uint32 { return binary.NativeEndian.Uint32(b) }

// MonoNow implements wire.Decoder.
func (d *FakeDecoder) MonoNow() time.Duration { return time.Duration(d.mono.Load()) }

// HealthErrorName implements wire.Decoder.
func (d *FakeDecoder) HealthErrorName(code uint16) string { return fmt.Sprintf("he %d", code) }

// Msg builds a reply message whose payload is v encoded for FakeDecoder;
// v == nil gives an empty payload.
func Msg(typ uint32, v any) imsg.Message {
	m := imsg.Message{Header: imsg.Header{Type: typ}}
	if v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		m.Data = b
	}
	m.Len = uint16(imsg.HeaderSize + len(m.Data))
	return m
}
