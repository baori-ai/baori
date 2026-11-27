package passkey

import (
	"encoding/binary"
	"errors"
)

// errShape is the answer of the CBOR reader to anything outside the few fixed shapes a server passkey sends: the
// attestation object of a registration with attestation "none" and the COSE key of an ES256 credential.
var errShape = errors.New("passkey: the authenticator sent a shape this server does not read")

// The CBOR major types the reader takes: unsigned and negative integers, byte and text strings, and maps. Arrays,
// tags, floats, indefinite lengths and every other form are refused.
const (
	majorUnsigned = 0
	majorNegative = 1
	majorBytes    = 2
	majorText     = 3
	majorMap      = 5
)

// maxItem is the longest string or map the reader takes, far above any honest credential.
const maxItem = 1024

// cbor reads one definite-length CBOR item at a time from the front of its bytes.
type cbor struct {
	b []byte
}

// head reads the initial byte and the argument of the next item: its major type and its value or length.
func (c *cbor) head() (byte, uint64, error) {
	if len(c.b) == 0 {
		return 0, 0, errShape
	}
	major, info := c.b[0]>>5, c.b[0]&0x1f
	c.b = c.b[1:]
	var size int
	switch {
	case info < 24:
		return major, uint64(info), nil
	case info == 24:
		size = 1
	case info == 25:
		size = 2
	case info == 26:
		size = 4
	default:
		return 0, 0, errShape
	}
	if len(c.b) < size {
		return 0, 0, errShape
	}
	var value uint64
	switch size {
	case 1:
		value = uint64(c.b[0])
	case 2:
		value = uint64(binary.BigEndian.Uint16(c.b))
	default:
		value = uint64(binary.BigEndian.Uint32(c.b))
	}
	c.b = c.b[size:]
	return major, value, nil
}

// integer reads an unsigned or negative integer that fits an int.
func (c *cbor) integer() (int, error) {
	major, value, err := c.head()
	if err != nil || value > maxItem {
		return 0, errShape
	}
	switch major {
	case majorUnsigned:
		return int(value), nil
	case majorNegative:
		return -1 - int(value), nil
	default:
		return 0, errShape
	}
}

// str reads a byte or text string of the major type asked for.
func (c *cbor) str(want byte) ([]byte, error) {
	major, length, err := c.head()
	if err != nil || major != want || length > uint64(len(c.b)) {
		return nil, errShape
	}
	out := c.b[:length]
	c.b = c.b[length:]
	return out, nil
}

// mapOf reads the head of a map and gives its number of pairs.
func (c *cbor) mapOf() (int, error) {
	major, pairs, err := c.head()
	if err != nil || major != majorMap || pairs > maxItem {
		return 0, errShape
	}
	return int(pairs), nil
}
