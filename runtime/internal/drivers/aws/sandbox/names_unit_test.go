package sandbox_test

import (
	"crypto/rand"
	"regexp"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

// bucketName is what S3 accepts: 3 to 63 lowercase letters, digits and hyphens.
var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)

// @obligation AC-49
// Covers AC-49
func TestAC49TwoProcessesInTheSameSecondChooseDifferentCompanyNames(t *testing.T) {
	fixed := time.Date(2026, 11, 24, 21, 30, 5, 0, time.UTC)
	first, second := companyName(fixed, rand.Reader), companyName(fixed, rand.Reader)
	if first == second {
		t.Fatalf("two names made in the same second are both %s", first)
	}
}

// @obligation AC-50
// Covers AC-50
func TestAC50ACompanyNameFitsTheBucketAndEnvironmentNamesBuiltFromIt(t *testing.T) {
	location := drivers.LocationRef{ID: "123456789012/eu-west-3"}
	for range 50 {
		name := companyName(time.Now(), rand.Reader)
		id := driver.EnvironmentID(location, drivers.Environment{Name: "production", Company: name})
		bucket := id + "-123456789012"
		if len(name) > 63 || !bucketName.MatchString(name) || len(id) > 48 || !bucketName.MatchString(bucket) {
			t.Fatalf("the name %s gives the environment %s and the bucket %s", name, id, bucket)
		}
	}
}
