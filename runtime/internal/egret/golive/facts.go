package golive

import (
	"context"
	"strings"
	"time"
)

// Signer is one person who signed a production release or its approval, as the page shows it: the plain name the
// trust policy gives their key, never a key id, the role of the signature and when it was made.
type Signer struct {
	Name string
	Role string
	At   time.Time
}

// Facts are what the Go live page shows besides the digest and the environment: every signer of the release and its
// approval, and the services the release can touch in that environment, by plain name.
type Facts struct {
	Signers  []Signer
	Services []string
}

// signerView is one signer row of the page.
type signerView struct {
	Name, Role, At string
}

// timeFormat is how the page writes a time: 26 November 2026 at 09:00 UTC.
const timeFormat = "2 January 2006 at 15:04 UTC"

// facts fills the signer rows and the reach sentence of the page. With no Facts bound it shows neither; a fact that
// cannot be read refuses the page rather than show a release without who signed it.
func (h handler) facts(ctx context.Context, v *view) error {
	if h.opts.Facts == nil {
		return nil
	}
	facts, err := h.opts.Facts(ctx, v.Digest)
	if err != nil {
		return err
	}
	for _, signer := range facts.Signers {
		v.Signers = append(v.Signers, signerView{
			Name: signer.Name, Role: signer.Role, At: signer.At.UTC().Format(timeFormat),
		})
	}
	v.Reach = ReachSentence(v.Environment, facts.Services)
	return nil
}

// ReachSentence is the reach of a release in one plain sentence: "In production this release can reach Stripe,
// Postgres and Slack." or, with none, that it reaches no outside service.
func ReachSentence(environment string, services []string) string {
	switch len(services) {
	case 0:
		return "In " + environment + " this release can reach no outside service."
	case 1:
		return "In " + environment + " this release can reach " + services[0] + "."
	default:
		last := len(services) - 1
		return "In " + environment + " this release can reach " + strings.Join(services[:last], ", ") + " and " +
			services[last] + "."
	}
}
