package callback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// Path is the fixed route of the model webhooks, one per model connection: <Path><connection>.
const Path = "/callbacks/models/"

// Kept is how long a webhook delivery id is kept on the front desk: the provider retries a delivery for 72 hours.
const Kept = 72 * time.Hour

const mostBody = 1 << 20

// Webhook takes a model provider's webhook for one connection. It checks the signature before anything else, so an
// unsigned, forged or stale delivery reads nothing; a delivery seen before is acknowledged once more and changes
// nothing; any other fetches the response its event names by id and gives it to the step that saved that id, through
// first answer wins. The event body is never taken as the answer.
type Webhook struct {
	Connection string
	// Tenant is the tenant the de-duplication mark is kept under on the desk, the guard's own.
	Tenant string
	// Secret reads the connection's webhook signing secret, by name, through the secrets reader.
	Secret   func() (string, error)
	Desk     frontdesk.Desk
	Provider Provider
	Answer   func(ref tickets.Ref, payload any) (bool, error)
	// Verdict is the control in force for an answer: under Stop a delivery is refused as stopped. Nil refuses none.
	Verdict func() (seams.Verdict, error)
	Now     func() time.Time
	Logger  *slog.Logger
}

// SecretName is the name a connection's webhook secret is read under, such as OPENAI_WEBHOOK_SECRET.
func SecretName(connection string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, connection)
	return strings.ToUpper(name) + "_WEBHOOK_SECRET"
}

// CheckSecretNames refuses, at start, model connection names whose webhook secret names could not be read or would be
// shared, each with the sentence that says the fix: a name the secrets reader refuses, such as one starting with a
// digit, and two names that differ only in punctuation or case, such as open-ai and open_ai.
func CheckSecretNames(connections []string) error {
	seen := map[string]string{}
	for _, connection := range connections {
		name := SecretName(connection)
		if !secretPattern.MatchString(name) {
			return fmt.Errorf("the model connection %s would read its webhook secret as %s, which is not a name of "+
				"letters, digits and underscores starting with a letter, of at most 128; rename the connection to "+
				"start with a letter in the connections and models files, then run baori build", connection, name)
		}
		if other, taken := seen[name]; taken {
			return fmt.Errorf("the model connections %s and %s would both read their webhook secret as %s; rename "+
				"one of them so the names differ in more than punctuation or case, then run baori build", other,
				connection, name)
		}
		seen[name] = connection
	}
	return nil
}

// secretPattern is the name the secrets reader takes, with a letter first.
var secretPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,127}$`)

func (h Webhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, mostBody))
	secret, secretErr := h.Secret()
	if err != nil || secretErr != nil {
		h.refuse(w, http.StatusServiceUnavailable, "the webhook could not be read", errors.Join(err, secretErr))
		return
	}
	delivery, err := openai.Verify(secret, r.Header, body, h.Now())
	if err != nil {
		h.refuse(w, http.StatusUnauthorized, "a model webhook was refused", err)
		return
	}
	if h.stopped(w) {
		return
	}
	key := frontdesk.Key{Tenant: h.Tenant, Kind: frontdesk.WebhookDedup, Name: "model:" + h.Connection + ":" + delivery.ID}
	outcome, err := h.Desk.Put(r.Context(), frontdesk.Put{
		Item: frontdesk.Item{Key: key, Value: []byte(`1`), ExpiresAt: h.Now().Add(Kept)}, OnlyIfAbsent: true,
	})
	if err != nil {
		h.refuse(w, http.StatusServiceUnavailable, "a model webhook could not be marked seen", err)
		return
	}
	if outcome == frontdesk.Exists || !strings.HasPrefix(delivery.Type, "response.") {
		w.WriteHeader(http.StatusOK)
		return
	}
	err = h.take(r.Context(), delivery.Response)
	if errors.Is(err, ErrNotSaved) {
		h.Logger.Warn("a model webhook named a response no waiting step saved; nothing was applied",
			slog.String("connection", h.Connection), slog.String("responseId", delivery.Response))
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if err != nil {
		_ = h.Desk.Delete(context.WithoutCancel(r.Context()), key)
		h.refuse(w, http.StatusBadGateway, "a model webhook's response could not be given to its step", err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// stopped refuses a delivery under Stop, as the ticket route does, and one whose control cannot be read; it says
// whether it answered.
func (h Webhook) stopped(w http.ResponseWriter) bool {
	if h.Verdict == nil {
		return false
	}
	verdict, err := h.Verdict()
	if err != nil {
		h.refuse(w, http.StatusServiceUnavailable, "the control in force could not be read", err)
		return true
	}
	if verdict.Outcome != seams.OutcomeRefuse {
		return false
	}
	h.Logger.Info("a model webhook was refused as stopped", slog.String("connection", h.Connection))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusGone)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "stopped", "message": verdict.Sentence})
	return true
}

// take fetches a finished response and answers the step that saved its id under this connection; a step answered
// already, or gone, is no error, and a response no waiting step saved is ErrNotSaved.
func (h Webhook) take(ctx context.Context, id string) error {
	found, err := h.Provider.Fetch(ctx, h.Connection, id)
	if err != nil || !found.Finished {
		return err
	}
	ref, err := h.Provider.Parked(found, h.Connection, id)
	if err == nil {
		_, err = h.Answer(ref, found.Payload)
	}
	if errors.Is(err, tickets.ErrAnswered) || errors.Is(err, tickets.ErrGone) {
		return nil
	}
	return err
}

// refuse answers a delivery that changed nothing, logging the connection and the reason, never a header or the body.
func (h Webhook) refuse(w http.ResponseWriter, status int, what string, err error) {
	h.Logger.Info(what, slog.String("connection", h.Connection), slog.Int("status", status), slog.Any("error", err))
	w.WriteHeader(status)
}
