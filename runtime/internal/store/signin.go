package store

import "time"

// InstallationActor is the actor an installation-level sign-in is kept under, the one row a connection that does not
// belong to the end user has per tenant.
const InstallationActor = "installation"

// The kinds of pending sign-in: a personal link the guard minted for one person, and the state of a sign-in sent to
// the vendor.
const (
	PendingLink  = "link"
	PendingState = "state"
)

// Pending is a sign-in that has not come back yet, found by the digest of its single-use value, never the value. Its
// PKCE verifier is sealed text.
type Pending struct {
	Kind       string
	Digest     string
	Connection string
	Tenant     string
	Actor      string
	Verifier   string
	ExpiresAt  time.Time
}

// SignIn is one person's, or the installation's, sign-in to one connection: the tokens as sealed text bound to the
// connection, tenant and actor, the scopes granted, when the access token expires and whether the vendor refused a
// refresh. Nothing in it is a token in clear.
type SignIn struct {
	Connection  string
	Tenant      string
	Actor       string
	Sealed      string
	Scopes      []string
	ExpiresAt   time.Time
	NeedsSignIn bool
	At          time.Time
}

// SignInCount is how many people are signed in on one connection, with no name or actor in it.
type SignInCount struct {
	Connection string `json:"connection"`
	People     int    `json:"people"`
}

// SignIns keeps every connection sign-in across guard restarts, one row per tenant, connection and actor.
type SignIns interface {
	// SavePending keeps a pending sign-in until it is taken or expires.
	SavePending(Pending) error
	// TakePending removes a live pending sign-in of the kind and digest in one write and gives it back, so a second
	// take finds nothing; expired rows are purged on the way and are never given.
	TakePending(kind, digest string, now time.Time) (Pending, error)
	// SaveSignIn keeps a sign-in, replacing the one row of its tenant, connection and actor.
	SaveSignIn(SignIn) error
	// RenewSignIn replaces the sealed tokens and expiry of the row read, whose sealed text is still was, and gives
	// ErrNotFound when that row is gone or a new sign-in replaced it, so a refresh never brings back a withdrawn
	// sign-in nor overwrites one made while it was in flight.
	RenewSignIn(in SignIn, was string) error
	// ReadSignIn reads the sign-in of a tenant, connection and actor.
	ReadSignIn(connection, tenant, actor string) (SignIn, error)
	// MarkNeedsSignIn records a refused refresh in one write on the row read, whose sealed text is still was, and gives
	// ErrNotFound when that row is gone or a new sign-in replaced it.
	MarkNeedsSignIn(connection, tenant, actor, was string) error
	// DeleteSignIn removes the row for good and says whether one was there.
	DeleteSignIn(connection, tenant, actor string) (bool, error)
	// DeleteSignIns removes every sign-in of a tenant, of one connection or, when it is empty, of every connection.
	DeleteSignIns(connection, tenant string) (int, error)
	// ListSignIns lists a connection's sign-ins in one tenant by actor, those after the actor given, at most limit.
	ListSignIns(connection, tenant, after string, limit int) ([]SignIn, error)
	// CountSignIns gives the number of people signed in on each connection of one tenant, by
	// connection name. A row marked needs-sign-in is no person signed in, and a connection with only such rows is given
	// with 0, so its rows can still be found.
	CountSignIns(tenant string) ([]SignInCount, error)
	// LockSignIn takes the refresh lock of a row for the holder until the lease ends, when it is free or its lease
	// passed, by compare and set, and says whether this call took it.
	LockSignIn(connection, tenant, actor, holder string, now, until time.Time) (bool, error)
	// UnlockSignIn lets the lock go when the holder still has it.
	UnlockSignIn(connection, tenant, actor, holder string) error
}
