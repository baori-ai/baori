package door_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
)

const (
	rotatedValue = "fake-stripe-replaced-value"
	untilDay     = "2026-01-02"
)

// rotated is a delivery signed with the replaced secret, on a guard whose environment holds the env given.
func rotated(t *testing.T, env map[string]string, now time.Time) door.Received {
	t.Helper()
	body := `{"id":"evt_rotated_1"}`
	delivery := stripeDelivery(body)
	stamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(rotatedValue))
	mac.Write([]byte(stamp + "." + body))
	delivery.Header = http.Header{}
	delivery.Header.Set("Stripe-Signature", "t="+stamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
	delivery.Env = func(key string) string { return env[key] }
	delivery.Now = now
	return newDoor(t, false).Receive(delivery)
}

// TestAC41TD01M75WA9GXADeliverySignedWithTheReplacedSecretPassesDuringTheRotationAndFailsAfter performs the failure of
// TD-01M75WA9GXY3DEDHNY4TN1RQQT: a sender still signing with the replaced secret was refused the moment the secret
// changed; now it passes while <KEY>_PREVIOUS is set and before <KEY>_PREVIOUS_UNTIL, and is refused after either.
func TestAC41TD01M75WA9GXADeliverySignedWithTheReplacedSecretPassesDuringTheRotationAndFailsAfter(t *testing.T) {
	now := moment()
	during := map[string]string{stripeEnv: stripeValue, stripeEnv + door.PreviousSuffix: rotatedValue}
	if got := rotated(t, during, now); !got.Passed() {
		t.Fatalf("the replaced secret with no end date was refused: %+v", got)
	}
	during[stripeEnv+door.UntilSuffix] = now.Add(time.Hour).Format(time.RFC3339)
	if got := rotated(t, during, now); !got.Passed() {
		t.Fatalf("the replaced secret before its end was refused: %+v", got)
	}
	if got := rotated(t, during, now.Add(time.Hour)); got.Passed() || got.Status != http.StatusUnauthorized {
		t.Fatalf("the replaced secret at its end was taken: %+v", got)
	}
	unset := map[string]string{stripeEnv: stripeValue}
	if got := rotated(t, unset, now); got.Passed() {
		t.Fatalf("the replaced secret with no previous secret set was taken: %+v", got)
	}
	other := map[string]string{stripeEnv: stripeValue, "OTHER_WEBHOOK_SECRET" + door.PreviousSuffix: rotatedValue}
	if got := rotated(t, other, now); got.Passed() {
		t.Fatalf("another connection's previous secret verified this connection's delivery: %+v", got)
	}
}

func TestAC41AnEndDateEndsTheWindowAtTheStartOfThatDayAndAnUnreadableOneEndsItNow(t *testing.T) {
	env := map[string]string{stripeEnv + door.PreviousSuffix: rotatedValue, stripeEnv + door.UntilSuffix: untilDay}
	read := func(key string) string { return env[key] }
	day, _ := time.Parse(time.DateOnly, untilDay)
	if door.Previous(read, stripeEnv, day.Add(-time.Second)) != rotatedValue {
		t.Fatal("the previous secret was not taken the second before its end date")
	}
	if door.Previous(read, stripeEnv, day) != "" {
		t.Fatal("the previous secret was taken on its end date")
	}
	env[stripeEnv+door.UntilSuffix] = "next week"
	if door.Previous(read, stripeEnv, day.Add(-48*time.Hour)) != "" {
		t.Fatal("an end date that does not read kept the previous secret")
	}
	if door.Previous(read, "", day) != "" {
		t.Fatal("a route naming no secret took a previous one")
	}
}
