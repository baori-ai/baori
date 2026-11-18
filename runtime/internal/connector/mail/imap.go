package mail

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
)

// mailbox is the one mailbox the read tools open, read-only.
const mailbox = "INBOX"

// starttls upgrades a plain IMAP connection: the server must greet, list STARTTLS among its capabilities and answer
// the STARTTLS command OK. Nothing else, and no credential, is sent before TLS completes.
func starttls(plain net.Conn) error {
	w := newWire(plain, connections.DefaultMaxAnswer)
	if err := w.greeting(); err != nil {
		return err
	}
	listed, err := w.command("CAPABILITY")
	if err != nil {
		return err
	}
	if !slices.Contains(capabilities(listed), "STARTTLS") {
		return errNoUpgrade
	}
	if _, err := w.command("STARTTLS"); err != nil {
		return fmt.Errorf("the STARTTLS upgrade was refused: %w", err)
	}
	return nil
}

// reading runs one read on the mailbox opened with EXAMINE, never SELECT, after LOGIN over TLS, and logs out. A read
// tool can change no flag and no other mailbox state.
func (s *session) reading(ctx context.Context, read func(*wire) (any, error)) (any, error) {
	endpoint := s.mail.IMAP
	held, err := s.dial(ctx, endpoint, starttls)
	if err != nil {
		return nil, err
	}
	defer func() { _ = held.Close() }()
	s.deadline(ctx, held)
	w := newWire(held, s.policy.MaxAnswer)
	if endpoint.TLS == connections.TLSImplicit {
		if err := w.greeting(); err != nil {
			return nil, stated(fmt.Errorf("connection %s: %w", s.connection, err))
		}
	}
	if err := s.signIn(ctx, w); err != nil {
		return nil, err
	}
	if _, err := w.command("EXAMINE " + `"` + mailbox + `"`); err != nil {
		return nil, s.failed(err)
	}
	output, err := read(w)
	if err != nil {
		return nil, s.failed(err)
	}
	_, _ = w.command("LOGOUT")
	return output, nil
}

func (s *session) login(w *wire) error {
	user, err := quoted(s.username)
	if err != nil {
		return stated(fmt.Errorf("connection %s: the username cannot be sent: %w", s.connection, err))
	}
	password, err := quoted(s.password)
	if err != nil {
		return stated(fmt.Errorf("connection %s: the password cannot be sent: %w", s.connection, err))
	}
	if _, err := w.command("LOGIN " + user + " " + password); err != nil {
		return stated(fmt.Errorf("%w: connection %s: the IMAP server refused the username and password",
			connector.ErrSignIn, s.connection))
	}
	return nil
}

func (s *session) failed(err error) error {
	if errors.Is(err, connections.ErrTooLarge) {
		return stated(fmt.Errorf("connection %s: %w", s.connection, err))
	}
	return &connector.Failure{Message: fmt.Sprintf("connection %s: %s", s.connection, err), Untrusted: true}
}

// fetched is each message a UID FETCH of BODY.PEEK[] answered, by its UID.
func fetched(responses []response) map[string][]byte {
	found := map[string][]byte{}
	for _, got := range responses {
		fields := strings.Fields(strings.ReplaceAll(got.text, "(", " "))
		at := slices.Index(fields, "UID")
		if at < 0 || at+1 >= len(fields) || len(got.literals) == 0 || !strings.Contains(got.text, "FETCH") {
			continue
		}
		found[fields[at+1]] = got.literals[0]
	}
	return found
}

// fetch reads whole messages by UID with BODY.PEEK[], which never sets the Seen flag.
func fetch(w *wire, uids []string) (map[string][]byte, error) {
	if len(uids) == 0 {
		return map[string][]byte{}, nil
	}
	responses, err := w.command("UID FETCH " + strings.Join(uids, ",") + " (UID BODY.PEEK[])")
	if err != nil {
		return nil, err
	}
	return fetched(responses), nil
}
