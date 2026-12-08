package connections

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"slices"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// schemeMail is the door of a mail connection: TLS over TCP to its declared SMTP and IMAP ports only.
const schemeMail = "mail"

func mailDoor(mail *Mail) Door {
	return Door{Scheme: schemeMail, Ports: []int{mail.SMTP.Port, mail.IMAP.Port}}
}

// DialTCP opens a fenced TCP connection from a mail connection to one of its declared hosts on one of its declared
// ports: the host resolved once, every address it answers checked, and the checked address dialled, so a lookup that
// changes after the check never reaches the dial. Nothing is sent on it yet.
func (t *Table) DialTCP(ctx context.Context, fence Fence, connection string, endpoint Endpoint) (net.Conn, error) {
	door := t.DoorOf(connection)
	if door.Scheme != schemeMail || !slices.Contains(door.Ports, endpoint.Port) {
		return nil, fmt.Errorf("%w: connection %s may use only %s on port %v, not port %d", ErrFenced, connection,
			door.Scheme, door.Ports, endpoint.Port)
	}
	if !t.Allows(connection, endpoint.Host) {
		return nil, fmt.Errorf("%w: connection %s does not declare the host %s", ErrFenced, connection,
			endpoint.Host)
	}
	return fence.dialer(connection)(ctx, "tcp", net.JoinHostPort(endpoint.Host, strconv.Itoa(endpoint.Port)))
}

// Secure completes a TLS handshake on a fenced connection before it returns: TLS 1.2 at least (TLS 1.3 with the
// suite's key exchange for a fence made with ForBaori), the certificate verified against the declared host with the
// fence's roots, and no setting that skips the check. A server that does not speak TLS, or whose certificate is not
// trusted for the host, is refused and the connection closed. What the handshake agreed is recorded.
func (t *Table) Secure(ctx context.Context, fence Fence, connection string, plain net.Conn, host string) (
	*tls.Conn, error,
) {
	config, class := fence.tlsFor()
	config.ServerName = host
	secured := tls.Client(plain, config)
	if err := secured.HandshakeContext(ctx); err != nil {
		_ = plain.Close()
		return nil, fmt.Errorf("%w: connection %s: the TLS handshake with %s did not complete, so nothing was sent: %w",
			ErrFenced, connection, host, err)
	}
	fence.Recorder().Record(transit.Observe(host, class, secured.ConnectionState(), time.Now()))
	return secured, nil
}

// DialTLS opens a fenced implicit TLS connection to a mail connection's endpoint, the handshake complete.
func (t *Table) DialTLS(ctx context.Context, fence Fence, connection string, endpoint Endpoint) (*tls.Conn, error) {
	plain, err := t.DialTCP(ctx, fence, connection, endpoint)
	if err != nil {
		return nil, err
	}
	return t.Secure(ctx, fence, connection, plain, endpoint.Host)
}

// Recorder is where the fence records what each connection agreed: its own Agreements, else the process's shared
// recorder.
func (f Fence) Recorder() transit.Recorder {
	if f.Agreements != nil {
		return f.Agreements
	}
	return transit.Shared()
}
