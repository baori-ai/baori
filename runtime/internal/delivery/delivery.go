// Package delivery sends the outcome of a run to the address its caller picked by name: a store decorator that arms
// the first deliver wake when the run ends, the keyed wake handler that signs and posts each attempt over the fenced
// transport, and the retry ladder between attempts. Delivery is at least once; receivers dedupe on Baori-Delivery.
package delivery

import (
	"fmt"
	"time"
)

// MaxAttempts is the most attempts one delivery makes: the first at run end, then one after each wait of Ladder.
const MaxAttempts = 6

// AttemptTimeout bounds one attempt as a whole: connect, TLS, request and response.
const AttemptTimeout = 10 * time.Second

// ResponseCap is the most bytes of a receiver's answer an attempt reads before it drops the rest unread.
const ResponseCap = 4 << 10

// OutputCap is the largest encoded run output a body carries; a larger one is left out and the body points to the run.
const OutputCap = 256 << 10

// BodyVersion is the version of the posted body's shape.
const BodyVersion = 1

// LeaseScope is the store lease scope that keeps two deliver wakes of one run from sending at once.
const LeaseScope = "delivery"

// leaseFor is how long one attempt holds its run's delivery lease; it outlives the attempt timeout.
const leaseFor = time.Minute

// Ladder is the wait after each failed attempt before the next: 1m, 5m, 30m, 2h, then 12h before the sixth.
func Ladder() []time.Duration {
	return []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour}
}

// The fixed failure classes an attempt ends with. A recorded failure names one of these and the address name only.
const (
	ClassRefused  = "refused address"
	ClassURL      = "not an https url"
	ClassTLS      = "tls"
	ClassTimeout  = "timeout"
	ClassNetwork  = "network"
	ClassStatus   = "status"
	ClassRemoved  = "removed declaration"
	ClassSecret   = "missing secret"
	ClassSchedule = "not scheduled"
)

// Outcome is how one attempt ended: delivered, or the failure class, the receiver's status for a status failure, and
// whether a later attempt may still succeed.
type Outcome struct {
	Delivered bool
	Retry     bool
	Class     string
	Status    int
}

// stop is a failure no later attempt fixes.
func stop(class string) Outcome {
	return Outcome{Class: class}
}

// retry is a failure a later attempt may get past.
func retry(class string) Outcome {
	return Outcome{Class: class, Retry: true}
}

// classOf names the failure for a log line: the class, with the status for a status failure.
func (o Outcome) classOf() string {
	if o.Class == ClassStatus {
		return fmt.Sprintf("%s %d", o.Class, o.Status)
	}
	return o.Class
}

// Sentence is the plain words the run shows for a failed attempt: the address name and what went wrong, never the
// url, an address it resolved to, the receiver's answer or the secret.
func Sentence(address string, outcome Outcome) string {
	why := map[string]string{
		ClassRefused: "its url resolves to an address a delivery never reaches (private, loopback, link-local or " +
			"metadata); point the declaration at a public https address",
		ClassURL:     "its url is not an https url without credentials; declare an https url in baori.config.ts",
		ClassTLS:     "the TLS connection to the receiver failed; check the receiver's certificate",
		ClassTimeout: "the receiver did not answer within 10 seconds; check the receiver is up and answers quickly",
		ClassNetwork: "the receiver could not be reached over the network; check the receiver is up",
		ClassRemoved: "the address is no longer declared in baori.config.ts; declare it again or call without it",
		ClassSecret:  "its secret is not set in the guard environment; set the secret the declaration names",
		ClassSchedule: "the first delivery attempt could not be scheduled with the wake scheduler; check the " +
			"scheduler is reachable and the guard may create schedules, then start the run again",
	}[outcome.Class]
	if outcome.Class == ClassStatus {
		why = fmt.Sprintf("the receiver answered status %d; make the receiver answer 2xx", outcome.Status)
	}
	return fmt.Sprintf("The delivery to the address %q failed (%s): %s.", address, outcome.classOf(), why)
}
