package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// DatabaseCASetting names the PEM CA certificate of the run database on a cloud install, as the DigitalOcean driver
// binds it from the managed cluster's CA_CERT. When it is set the guard checks the server's certificate against it.
const DatabaseCASetting = "BAORI_DATABASE_CA"

// ErrDatabaseCA refuses a CA certificate setting that holds no PEM certificate.
var ErrDatabaseCA = errors.New("the run database's CA certificate cannot be read")

// OpenTrusting is Open for a server whose certificate the CA given signs, as a managed database's own CA does: the url
// is opened as verify-full whatever TLS mode it names, and the server's certificate must chain to that CA alone and
// name the host the url names, over TLS 1.2 or later. A CA that holds no PEM certificate is refused before any dial,
// so the password is never sent to a server that cannot be checked.
func OpenTrusting(ctx context.Context, connection, address string, pool Pool, ca string) (*Store, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(ca)) {
		return nil, fmt.Errorf("%w: %s holds no PEM certificate; set it to the database's CA certificate, as the "+
			"driver's bind variable does, and start again", ErrDatabaseCA, DatabaseCASetting)
	}
	return openWith(ctx, connection, fullyVerified(address), func(config pgx.ConnConfig) *sql.DB {
		trust(&config, roots)
		return stdlib.OpenDB(config)
	}, pool)
}

// fullyVerified sets the url's TLS mode to verify-full, replacing any mode it names.
func fullyVerified(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	query := parsed.Query()
	query.Set("sslmode", "verify-full")
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// trust makes every address of the connection check its server's certificate against roots alone.
func trust(config *pgx.ConnConfig, roots *x509.CertPool) {
	config.TLSConfig = trusted(config.Host, roots)
	for _, fallback := range config.Fallbacks {
		fallback.TLSConfig = trusted(fallback.Host, roots)
	}
}

// trusted is the TLS of a database server: a vendor destination, TLS 1.2 or later, its agreement recorded.
func trusted(host string, roots *x509.CertPool) *tls.Config {
	config := transit.Vendor(roots)
	config.ServerName = host
	return transit.Watch(config, transit.ClassVendor, nil)
}
