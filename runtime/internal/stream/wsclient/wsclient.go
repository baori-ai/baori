// Package wsclient is the smallest WebSocket client the runtime's proofs need, on the standard library alone: it
// dials ws:// and wss:// addresses, sends masked text, ping and close frames of any size, reads frames one at a time,
// answers a ping with a pong and reports a close frame as a *CloseError carrying its code. It does not join
// fragmented messages: each frame is read as it arrives.
package wsclient

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6455 fixes SHA-1 for Sec-WebSocket-Accept; it protects nothing
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// The frame opcodes of RFC 6455.
const (
	OpContinuation = 0x0
	OpText         = 0x1
	OpBinary       = 0x2
	OpClose        = 0x8
	OpPing         = 0x9
	OpPong         = 0xA
)

// The close codes the client reports itself: no code in the close frame, and a connection gone without one.
const (
	CodeNoStatus = 1005
	CodeAbnormal = 1006
)

// MaxRead is the largest frame payload Read accepts, so a broken length never allocates without bound.
const MaxRead = 16 << 20

const (
	acceptGUID  = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	dialTimeout = 10 * time.Second
	finBit      = 0x80
	maskBit     = 0x80
	opMask      = 0x0F
	lengthMask  = 0x7F
	length16    = 126
	length64    = 127
)

var (
	// ErrHandshake is returned when the server does not upgrade the connection as RFC 6455 says.
	ErrHandshake = errors.New("wsclient: the server refused the WebSocket upgrade")
	// ErrTooLarge is returned when a frame announces a payload over MaxRead.
	ErrTooLarge = errors.New("wsclient: the frame is larger than MaxRead")
)

// CloseError is a close frame the server sent: its code and reason.
type CloseError struct {
	Code   int
	Reason string
}

func (e *CloseError) Error() string {
	return fmt.Sprintf("wsclient: the server closed the connection with %d %q", e.Code, e.Reason)
}

// Frame is one frame read from the server.
type Frame struct {
	Op   byte
	Data []byte
}

// Conn is a client connection.
type Conn struct {
	conn   net.Conn
	reader *bufio.Reader
	write  sync.Mutex
}

// Dialer dials a WebSocket address. TLS, when set, is used for wss:// addresses; nil uses the system roots. Class is
// the destination class the caller declares for the agreement each wss:// connection records; empty is a vendor.
type Dialer struct {
	TLS     *tls.Config
	Timeout time.Duration
	Class   transit.Class
}

// Dial dials a ws:// or wss:// address with the zero Dialer.
func Dial(ctx context.Context, address string, header http.Header) (*Conn, error) {
	return Dialer{}.Dial(ctx, address, header)
}

// Dial opens the TCP or TLS connection to the address and upgrades it.
func (d Dialer) Dial(ctx context.Context, address string, header http.Header) (*Conn, error) {
	target, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("wsclient: parsing %q: %w", address, err)
	}
	secure := false
	switch target.Scheme {
	case "ws":
	case "wss":
		secure = true
	default:
		return nil, fmt.Errorf("wsclient: %q is not a ws:// or wss:// address", address)
	}
	conn, err := d.open(ctx, target, secure)
	if err != nil {
		return nil, err
	}
	client, err := Handshake(conn, target, header)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return client, nil
}

// open opens the TCP connection, or the TLS one for wss://, to the address's host, on the scheme's port when it names
// none.
func (d Dialer) open(ctx context.Context, target *url.URL, secure bool) (net.Conn, error) {
	host := target.Host
	if target.Port() == "" {
		host = net.JoinHostPort(target.Hostname(), map[bool]string{false: "80", true: "443"}[secure])
	}
	timeout := d.Timeout
	if timeout == 0 {
		timeout = dialTimeout
	}
	var dialer interface {
		DialContext(ctx context.Context, network, address string) (net.Conn, error)
	} = &net.Dialer{Timeout: timeout}
	if secure {
		config := &tls.Config{MinVersion: tls.VersionTLS12}
		if d.TLS != nil {
			config = d.TLS.Clone()
		}
		if config.ServerName == "" {
			config.ServerName = target.Hostname()
		}
		config = transit.Watch(config, d.Class, nil)
		dialer = &tls.Dialer{NetDialer: &net.Dialer{Timeout: timeout}, Config: config}
	}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("wsclient: dialing %s: %w", host, err)
	}
	return conn, nil
}

// Handshake upgrades an open connection to the address's path and query, with the extra request headers.
func Handshake(conn net.Conn, target *url.URL, header http.Header) (*Conn, error) {
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	key := base64.StdEncoding.EncodeToString(nonce)
	request := &http.Request{
		Method: http.MethodGet, URL: &url.URL{Path: target.Path, RawPath: target.RawPath, RawQuery: target.RawQuery},
		Host: target.Host, Header: http.Header{}, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
	}
	if request.URL.Path == "" {
		request.URL.Path = "/"
	}
	for name, values := range header {
		request.Header[name] = values
	}
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", key)
	if err := request.Write(conn); err != nil {
		return nil, fmt.Errorf("wsclient: sending the upgrade: %w", err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return nil, fmt.Errorf("wsclient: reading the upgrade answer: %w", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusSwitchingProtocols {
		return nil, fmt.Errorf("%w: it answered %d", ErrHandshake, response.StatusCode)
	}
	if response.Header.Get("Sec-WebSocket-Accept") != Accept(key) {
		return nil, fmt.Errorf("%w: its Sec-WebSocket-Accept does not match the key", ErrHandshake)
	}
	return &Conn{conn: conn, reader: reader}, nil
}

// Accept is the Sec-WebSocket-Accept a server answers a key with.
func Accept(key string) string {
	sum := sha1.Sum([]byte(key + acceptGUID)) //nolint:gosec // fixed by RFC 6455
	return base64.StdEncoding.EncodeToString(sum[:])
}

// WriteText sends one text frame.
func (c *Conn) WriteText(data []byte) error { return c.WriteFrame(OpText, data) }

// Ping sends a ping frame.
func (c *Conn) Ping(data []byte) error { return c.WriteFrame(OpPing, data) }

// WriteFrame sends one final, masked frame with the opcode.
func (c *Conn) WriteFrame(op byte, data []byte) error {
	c.write.Lock()
	defer c.write.Unlock()
	_, err := c.conn.Write(AppendFrame(nil, op, data, true))
	if err != nil {
		return fmt.Errorf("wsclient: writing a %d byte frame: %w", len(data), err)
	}
	return nil
}

// AppendFrame appends one final frame to b, masked with a random key when masked is set, as a client must.
func AppendFrame(b []byte, op byte, data []byte, masked bool) []byte {
	b = append(b, finBit|op)
	bit := byte(0)
	if masked {
		bit = maskBit
	}
	switch size := len(data); {
	case size < length16:
		b = append(b, bit|byte(size))
	case size <= 0xFFFF:
		b = binary.BigEndian.AppendUint16(append(b, bit|length16), uint16(size))
	default:
		b = binary.BigEndian.AppendUint64(append(b, bit|length64), uint64(size))
	}
	if !masked {
		return append(b, data...)
	}
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	b = append(b, mask...)
	for i, v := range data {
		b = append(b, v^mask[i%4])
	}
	return b
}

// SetReadDeadline sets when a waiting Read gives up.
func (c *Conn) SetReadDeadline(t time.Time) error { return c.conn.SetReadDeadline(t) }

// Read reads the next frame that is not a ping: a ping is answered with a pong and reading goes on. A close frame
// is answered and returned as a *CloseError; a connection gone without one as a *CloseError with CodeAbnormal.
func (c *Conn) Read() (Frame, error) {
	for {
		frame, err := ReadFrame(c.reader)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
				return Frame{}, &CloseError{Code: CodeAbnormal, Reason: err.Error()}
			}
			return Frame{}, err
		}
		switch frame.Op {
		case OpPing:
			if err := c.WriteFrame(OpPong, frame.Data); err != nil {
				return Frame{}, err
			}
		case OpClose:
			_ = c.WriteFrame(OpClose, frame.Data)
			return Frame{}, closeOf(frame.Data)
		default:
			return frame, nil
		}
	}
}

func closeOf(data []byte) *CloseError {
	if len(data) < 2 {
		return &CloseError{Code: CodeNoStatus}
	}
	return &CloseError{Code: int(binary.BigEndian.Uint16(data)), Reason: string(data[2:])}
}

// ReadFrame reads one frame, unmasking it when the sender masked it.
func ReadFrame(r io.Reader) (Frame, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return Frame{}, err
	}
	size, err := lengthOf(r, head[1]&lengthMask)
	if err != nil {
		return Frame{}, err
	}
	if size > MaxRead {
		return Frame{}, fmt.Errorf("%w: %d bytes", ErrTooLarge, size)
	}
	var mask []byte
	if head[1]&maskBit != 0 {
		mask = make([]byte, 4)
		if _, err := io.ReadFull(r, mask); err != nil {
			return Frame{}, err
		}
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return Frame{}, err
	}
	for i := range mask {
		for j := i; j < len(data); j += 4 {
			data[j] ^= mask[i]
		}
	}
	return Frame{Op: head[0] & opMask, Data: data}, nil
}

// lengthOf reads the payload length a frame's 7 bit length announces: itself, or the 16 or 64 bit length after it.
func lengthOf(r io.Reader, short byte) (uint64, error) {
	switch short {
	case length16:
		long := make([]byte, 2)
		if _, err := io.ReadFull(r, long); err != nil {
			return 0, err
		}
		return uint64(binary.BigEndian.Uint16(long)), nil
	case length64:
		long := make([]byte, 8)
		if _, err := io.ReadFull(r, long); err != nil {
			return 0, err
		}
		return binary.BigEndian.Uint64(long), nil
	}
	return uint64(short), nil
}

// Close sends a normal close frame and closes the connection.
func (c *Conn) Close() error {
	_ = c.WriteFrame(OpClose, binary.BigEndian.AppendUint16(nil, 1000))
	return c.conn.Close()
}
