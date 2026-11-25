package sandbox_test

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"time"
)

// companyName is the sandbox company an environment is attached under: the time to the second and a random suffix,
// so two go test processes started in the same second never choose the same environment, bucket or role. It is
// lowercase letters, digits and hyphens, well inside the name lengths the AWS driver builds from it.
func companyName(now time.Time, random io.Reader) string {
	suffix := make([]byte, 3)
	if _, err := io.ReadFull(random, suffix); err != nil {
		_, _ = rand.Read(suffix)
	}
	return "baori-" + now.UTC().Format("0102150405") + "-" + hex.EncodeToString(suffix)
}
