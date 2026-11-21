package driver

import (
	"crypto/ecdsa"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// Target is the name the deploy command registers the driver under: baori deploy --target aws.
const Target = "aws"

// KeyBaseImage names the image a function holds from attach until its first signed deploy.
const KeyBaseImage = "BAORI_AWS_BASE_IMAGE"

// ForDeploy is the driver baori deploy --target aws runs: the customer's own credentials read from the source the
// --credentials flag names (env, or env:<PREFIX>), the trusted key checked before every deploy, the endpoint seam and
// the base image read from the environment.
func ForDeploy(env func(string) string, key *ecdsa.PublicKey, source string) (*Driver, error) {
	if env == nil {
		env = func(string) string { return "" }
	}
	return New(Config{
		Env: env, Credentials: drivers.Credentials{Source: source}, Key: key, BaseImage: env(KeyBaseImage),
	})
}
