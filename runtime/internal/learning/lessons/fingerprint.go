package lessons

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Fingerprint is what a refusal is remembered by: the agent, kind, target, reason and the words of the lesson. It
// leaves out the runs and the numbers, so the same lesson found again next week has the same fingerprint.
func Fingerprint(l learning.Lesson) string {
	sum := sha256.New()
	for _, part := range []string{l.Agent, string(l.Kind), l.Target, l.Evidence.Reason, Words(l.Text)} {
		sum.Write([]byte(part))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// Confidence is how sure a lesson is, from 0 to 0.95: it grows with the runs behind it and with every further agent
// that found the same pattern.
func Confidence(runs, agents int) float64 {
	base := 1 - 1/(1+float64(max(runs, 0))/5)
	boosted := base + 0.05*float64(max(agents-1, 0))
	return math.Round(min(boosted, 0.95)*100) / 100
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewID makes a lesson id, L- and a 26 letter sortable id: ten characters of time and sixteen of chance.
func NewID(now time.Time) string {
	chance := make([]byte, 10)
	_, _ = rand.Read(chance)
	out := make([]byte, 0, 28)
	out = append(out, 'L', '-')
	millis := uint64(now.UnixMilli())
	for shift := 45; shift >= 0; shift -= 5 {
		out = append(out, crockford[(millis>>uint(shift))&31])
	}
	var bits uint64
	var held uint
	for _, b := range chance {
		bits, held = bits<<8|uint64(b), held+8
		for held >= 5 {
			out = append(out, crockford[(bits>>(held-5))&31])
			held -= 5
		}
	}
	return string(out)
}
