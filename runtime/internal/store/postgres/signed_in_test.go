package postgres_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// signIn is what a fake server read from the one client that signed in to it: the user and the password.
type signIn struct{ user, password string }

// passwordServer is a Postgres server at the wire boundary that asks the client for a clear-text password, records
// what it was given and refuses it, so the test sees exactly what the before-connect hook signed in with.
func passwordServer(t *testing.T) (string, <-chan signIn) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	got := make(chan signIn, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		got <- readSignIn(conn)
	}()
	return listener.Addr().String(), got
}

func readSignIn(conn net.Conn) signIn {
	backend := pgproto3.NewBackend(conn, conn)
	startup, err := backend.ReceiveStartupMessage()
	first, ok := startup.(*pgproto3.StartupMessage)
	if err != nil || !ok {
		return signIn{}
	}
	backend.Send(&pgproto3.AuthenticationCleartextPassword{})
	_ = backend.Flush()
	_ = backend.SetAuthType(pgproto3.AuthTypeCleartextPassword)
	message, _ := backend.Receive()
	password, _ := message.(*pgproto3.PasswordMessage)
	backend.Send(&pgproto3.ErrorResponse{Severity: "FATAL", Code: "28P01", Message: "password authentication failed"})
	_ = backend.Flush()
	if password == nil {
		return signIn{user: first.Parameters["user"]}
	}
	return signIn{user: first.Parameters["user"], password: password.Password}
}

// @obligation AC-50
func TestAC50ASignedInStoreSignsInWithThePasswordAskedForBeforeTheConnection(t *testing.T) {
	address, got := passwordServer(t)
	asked := 0
	password := func(context.Context) (string, error) {
		asked++
		return "fake-iam-token", nil
	}
	url := "postgres://baori%40acme.iam@" + address + "/postgres?sslmode=disable"
	_, err := postgres.OpenSignedIn(t.Context(), connection, url, postgres.DefaultPool(), password)
	seen := <-got
	if !errors.Is(err, postgres.ErrUnreachable) || strings.Contains(err.Error(), "fake-iam-token") {
		t.Fatalf("a refused sign-in gave %v", err)
	}
	if seen.user != "baori@acme.iam" || seen.password != "fake-iam-token" || asked == 0 {
		t.Fatalf("the server saw %+v after %d asks, want the IAM user and the asked password", seen, asked)
	}
}

var errNoToken = errors.New("no token")

func TestASignedInStoreWhosePasswordCannotBeHadNeverReachesTheServer(t *testing.T) {
	address, got := passwordServer(t)
	password := func(context.Context) (string, error) { return "", errNoToken }
	url := "postgres://baori@" + address + "/postgres?sslmode=disable"
	if _, err := postgres.OpenSignedIn(t.Context(), connection, url, postgres.DefaultPool(), password); !errors.Is(err,
		postgres.ErrUnreachable) {
		t.Fatalf("a password that cannot be had gave %v", err)
	}
	select {
	case seen := <-got:
		t.Fatalf("the server was reached by %+v", seen)
	default:
	}
}
