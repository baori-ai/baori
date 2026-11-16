// Package tokens keeps connection sign-ins in a SQL store: the pending sign-ins, the sealed tokens and the refresh
// locks, the same tables and statements in the embedded file and in Postgres.
package tokens

// Steps is version 5 of every SQL store: pending sign-ins by the digest of their single-use value, one sealed sign-in
// per tenant, connection and actor with its expiry and needs-sign-in flag in clear, and each row's refresh lock.
func Steps(nanos string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS signin_pending (kind TEXT NOT NULL, digest TEXT NOT NULL, connection TEXT NOT NULL,
			tenant TEXT NOT NULL, actor TEXT NOT NULL, verifier TEXT NOT NULL, expires ` + nanos + ` NOT NULL,
			PRIMARY KEY (kind, digest))`,
		`CREATE INDEX IF NOT EXISTS signin_pending_expires ON signin_pending (expires)`,
		`CREATE TABLE IF NOT EXISTS sign_ins (tenant TEXT NOT NULL, connection TEXT NOT NULL, actor TEXT NOT NULL,
			sealed TEXT NOT NULL, scopes TEXT NOT NULL, expires_at ` + nanos + ` NOT NULL,
			needs_sign_in INTEGER NOT NULL DEFAULT 0, signed_at ` + nanos + ` NOT NULL,
			PRIMARY KEY (tenant, connection, actor))`,
		`CREATE TABLE IF NOT EXISTS signin_locks (tenant TEXT NOT NULL, connection TEXT NOT NULL, actor TEXT NOT NULL,
			holder TEXT NOT NULL, lease_until ` + nanos + ` NOT NULL, PRIMARY KEY (tenant, connection, actor))`,
	}
}

// Down undoes version 5.
func Down() []string {
	return []string{
		`DROP TABLE IF EXISTS signin_locks`, `DROP TABLE IF EXISTS sign_ins`,
		`DROP TABLE IF EXISTS signin_pending`,
	}
}
