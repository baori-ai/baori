package store

import "time"

// ConsolePending is a console sign-in on its way, or a reconfirmation awaiting its callback, found by the digest of
// its single-use state, never the value. Its nonce, PKCE verifier, redirect and return path are kept until it is taken
// once.
type ConsolePending struct {
	Digest    string
	Nonce     string
	Verifier  string
	Redirect  string
	Back      string
	ExpiresAt time.Time
}

// ConsoleSession is a live console session, found by the digest of its single-use cookie value, never the value. It
// names the person and scopes the session to one environment and one company, and carries a last-seen idle bound and
// an absolute bound, both enforced on every read. AuthTime and AMR are when and how the person signed in, as the
// identity statement said, kept so freshness is judged from them after a restart; a session kept before AMR was
// recorded reads an empty AMR.
type ConsoleSession struct {
	Digest      string
	Issuer      string
	Subject     string
	Environment string
	Company     string
	AuthTime    time.Time
	AMR         []string
	IdleAt      time.Time
	AbsoluteAt  time.Time
}

// ConsoleSessions keeps the console sign-in's pending flows and its sessions across guard restarts, each found by a
// hashed digest and never by its value.
type ConsoleSessions interface {
	// SaveConsolePending keeps a pending console sign-in until it is taken or expires.
	SaveConsolePending(ConsolePending) error
	// TakeConsolePending removes a live pending sign-in of the digest in one write and gives it back, so a second take
	// finds nothing; expired rows are purged on the way and are never given.
	TakeConsolePending(digest string, now time.Time) (ConsolePending, error)
	// SaveConsoleSession keeps a console session, replacing any row of the same digest.
	SaveConsoleSession(ConsoleSession) error
	// RenewConsoleSession reads a live session by its digest and moves its idle bound to idleAt in one write, never past
	// the absolute bound; an idle or over-age session is purged and never given, so the idle bound always wins.
	RenewConsoleSession(digest string, now, idleAt time.Time) (ConsoleSession, error)
	// DropConsoleSession removes a session by its digest for good.
	DropConsoleSession(digest string) error
	// RecordConsoleNonce records the first use of an ID-token nonce until expiresAt and says whether this was its first
	// use, so a replayed statement, whose RecordConsoleNonce gives false, is refused.
	RecordConsoleNonce(digest string, now, expiresAt time.Time) (bool, error)
}
