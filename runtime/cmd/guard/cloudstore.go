package main

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/postgres/cloudsql"
)

// cloudDatabase is the name a cloud install's run database goes by in the log and in every sentence, never its url.
const cloudDatabase = "run-database"

// openCloud opens the run database of a cloud install whose image declared no store: the whole url in
// BAORI_DATABASE_URL, as the Azure and DigitalOcean drivers give it, else on Google Cloud the Cloud SQL socket as the
// IAM database user with a metadata token as the password. When BAORI_DATABASE_CA holds the database's CA
// certificate, as the DigitalOcean driver binds it, the server's certificate is checked against it (verify-full) and
// a CA that cannot be read refuses the start. Its front desk is the store's own table, as on any
// Postgres store.
func openCloud(ctx context.Context, s serving) (kept, error) {
	env := envOf(s)
	if address := env(postgres.DatabaseURLSetting); address != "" {
		ca := env(postgres.DatabaseCASetting)
		return openPostgresWith(s, cloudDatabase, func(pool postgres.Pool) (*postgres.Store, error) {
			if ca != "" {
				return postgres.OpenTrusting(ctx, cloudDatabase, address, pool, ca)
			}
			return postgres.Open(ctx, cloudDatabase, address, pool)
		})
	}
	connection, user := env(cloudsql.ConnectionSetting), env(cloudsql.UserSetting)
	if env("BAORI_TARGET") != targetGoogle || connection == "" || user == "" {
		return kept{}, fmt.Errorf("guard serve: this cloud install has no run database; set %s to the database's "+
			"whole url as a secret, or on Google Cloud set %s and %s, as the driver's attach does",
			postgres.DatabaseURLSetting, cloudsql.ConnectionSetting, cloudsql.UserSetting)
	}
	tokens, err := cloudsql.NewTokens(env, nowOf(s))
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return openPostgresWith(s, cloudDatabase, func(pool postgres.Pool) (*postgres.Store, error) {
		return postgres.OpenSignedIn(ctx, cloudDatabase, cloudsql.Address(connection, user), pool, tokens.Password)
	})
}

// openPostgresWith opens a Postgres store through open, after the memory key check a live guard on Postgres needs,
// with the pool limits the environment sets.
func openPostgresWith(s serving, name string, open func(postgres.Pool) (*postgres.Store, error)) (kept, error) {
	if _, err := memoryKeyOf(s); s.options.mode == engine.ModeLive && err != nil {
		return kept{}, fmt.Errorf("guard serve: the store connection %s is Postgres, and %s cannot be read (%w); set "+
			"it to the same 32 random bytes as 64 hex digits on every host, since each host would otherwise seal the "+
			"stored run inputs under its own key file and no other host could open them", name, memoryrules.KeyEnv, err)
	}
	pool, err := postgres.PoolFrom(envOf(s))
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	opened, err := open(pool)
	if err != nil {
		return kept{}, fmt.Errorf("guard serve: %w", err)
	}
	return keptOf(s, opened, postgres.Name, name)
}
