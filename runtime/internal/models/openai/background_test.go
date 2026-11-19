package openai_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
)

func startedRequest() models.Request {
	input := map[string]any{"subject": "a parcel"}
	return models.Request{Model: "gpt-5-mini", Prompt: "Classify.", Input: input, MaxTokens: 64}
}

func TestAC54StartSendsABackgroundCallWithItsMetadataAndGivesTheResponseID(t *testing.T) {
	s := &stub{status: http.StatusOK, body: `{"id":"resp_1","status":"queued"}`}
	meta := map[string]string{"step": "classify"}
	id, answer := openai.New(sentinel, s).Start(context.Background(), startedRequest(), meta)
	if id != "resp_1" || answer.Outcome != models.OutcomePending {
		t.Fatalf("start gave %q %+v", id, answer)
	}
	if s.request.URL.String() != "https://api.openai.com/v1/responses" || s.sent["background"] != true {
		t.Errorf("sent %s %v", s.request.URL, s.sent)
	}
	sentMeta, _ := s.sent["metadata"].(map[string]any)
	format, _ := s.sent["text"].(map[string]any)["format"].(map[string]any)
	if sentMeta["step"] != "classify" || format["schema"].(map[string]any)["type"] != "object" {
		t.Errorf("sent %v", s.sent)
	}
}

func TestAC54StartSaysHowACallThatDidNotStartEnded(t *testing.T) {
	cases := map[string]struct {
		s    *stub
		want string
	}{
		"busy":     {&stub{status: http.StatusTooManyRequests}, models.OutcomeTransient},
		"refused":  {&stub{status: http.StatusBadRequest}, models.OutcomeRefused},
		"down":     {&stub{err: errors.New("dial")}, models.OutcomeTransient},
		"not json": {&stub{status: http.StatusOK, body: `<html>`}, models.OutcomeTransient},
	}
	for name, c := range cases {
		if id, answer := openai.New(sentinel, c.s).Start(context.Background(), startedRequest(), nil); id != "" ||
			answer.Outcome != c.want || strings.Contains(answer.Reason, sentinel) {
			t.Errorf("%s gave %q %+v", name, id, answer)
		}
	}
	bad := startedRequest()
	bad.Input = func() {}
	_, answer := openai.New(sentinel, &stub{}).Start(context.Background(), bad, nil)
	if answer.Outcome != models.OutcomeRefused {
		t.Errorf("an input that cannot be sent gave %+v", answer)
	}
}

func fetch(t *testing.T, body string) (models.Answer, map[string]string) {
	t.Helper()
	s := &stub{status: http.StatusOK, body: body}
	answer, meta := openai.New(sentinel, s).Fetch(context.Background(), "resp_1")
	if s.request.Method != http.MethodGet || s.request.URL.Path != "/v1/responses/resp_1" {
		t.Errorf("fetched %s %s", s.request.Method, s.request.URL)
	}
	return answer, meta
}

func TestAC56FetchReadsAFinishedResponseWithItsUsageAndMetadata(t *testing.T) {
	answer, meta := fetch(t, `{"id":"resp_1","status":"completed","metadata":{"ticket":"t"},`+
		`"output":[{"content":[{"type":"reasoning","text":"x"},{"type":"output_text","text":"{\"kind\":\"parcel\"}"}]}],`+
		`"usage":{"input_tokens":120,"output_tokens":8,"input_tokens_details":{"cached_tokens":20}}}`)
	if answer.Outcome != models.OutcomeAnswered || answer.Output.(map[string]any)["kind"] != "parcel" {
		t.Fatalf("fetch gave %+v", answer)
	}
	if answer.TokensIn != 100 || answer.CacheRead != 20 || answer.TokensOut != 8 || meta["ticket"] != "t" {
		t.Errorf("fetch gave %+v %v", answer, meta)
	}
}

func TestAC56FetchSaysPendingUntilTheResponseFinishedAndHowItFailed(t *testing.T) {
	cases := map[string]string{
		`{"id":"r","status":"queued"}`:                              models.OutcomePending,
		`{"id":"r","status":"in_progress"}`:                         models.OutcomePending,
		`{"id":"r","status":"incomplete"}`:                          models.OutcomeInvalid,
		`{"id":"r","status":"failed"}`:                              models.OutcomeRefused,
		`{"id":"r","status":"cancelled"}`:                           models.OutcomeRefused,
		`{"id":"r","status":"completed","output":[]}`:               models.OutcomeInvalid,
		`{"id":"r","status":"completed","output":[{"content":[]}]}`: models.OutcomeInvalid,
	}
	for body, want := range cases {
		if answer, _ := fetch(t, body); answer.Outcome != want {
			t.Errorf("%s gave %+v", body, answer)
		}
	}
	answer, _ := openai.New(sentinel, &stub{status: http.StatusBadGateway}).Fetch(context.Background(), "resp_1")
	if answer.Outcome != models.OutcomeTransient {
		t.Errorf("a failed fetch gave %+v", answer)
	}
}

func TestAC60CancelPostsToTheResponseCancelAddress(t *testing.T) {
	s := &stub{status: http.StatusOK, body: `{"id":"resp_1","status":"cancelled"}`}
	if err := openai.New(sentinel, s).Cancel(context.Background(), "resp_1"); err != nil {
		t.Fatal(err)
	}
	if s.request.Method != http.MethodPost || s.request.URL.Path != "/v1/responses/resp_1/cancel" {
		t.Errorf("cancelled through %s %s", s.request.Method, s.request.URL)
	}
	err := openai.New(sentinel, &stub{status: http.StatusNotFound}).Cancel(context.Background(), "resp_1")
	if err == nil || strings.Contains(err.Error(), sentinel) {
		t.Errorf("a failed cancel gave %v", err)
	}
}

func TestAC62TheOpenAIDriverHasBackgroundMode(t *testing.T) {
	if _, ok := models.BackgroundOf(openai.New(sentinel, &stub{})); !ok {
		t.Error("the OpenAI driver has no background mode")
	}
}

const hookKey = "whsec_" + "c2VjcmV0LWtleS1mb3ItdGVzdHM="

func signedHeader(body string, at time.Time, key string) http.Header {
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(key, "whsec_"))
	mac := hmac.New(sha256.New, raw)
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac.Write([]byte("evt_1." + stamp + "." + body))
	header := http.Header{}
	header.Set("webhook-id", "evt_1")
	header.Set("webhook-timestamp", stamp)
	header.Set("webhook-signature", "v1,bm90LWl0 v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return header
}

func stamped(header http.Header, stamp string) http.Header {
	header.Set("webhook-timestamp", stamp)
	return header
}

func TestAC57AWebhookSignedWithTheSecretIsReadAndAnyOtherIsRefused(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	body := `{"id":"evt_1","type":"response.completed","data":{"id":"resp_1"}}`
	got, err := openai.Verify(hookKey, signedHeader(body, now, hookKey), []byte(body), now)
	if err != nil || got.Response != "resp_1" || got.ID != "evt_1" || got.Type != "response.completed" {
		t.Fatalf("a signed delivery gave %+v %v", got, err)
	}
	other := "whsec_" + base64.StdEncoding.EncodeToString([]byte("another"))
	refused := map[string]struct {
		header http.Header
		body   string
	}{
		"unsigned":      {http.Header{}, body},
		"wrong hookKey": {signedHeader(body, now, other), body},
		"changed body":  {signedHeader(body, now, hookKey), strings.Replace(body, "resp_1", "resp_2", 1)},
		"too old":       {signedHeader(body, now.Add(-6*time.Minute), hookKey), body},
		"no response":   {signedHeader(`{"data":{}}`, now, hookKey), `{"data":{}}`},
		"bad timestamp": {stamped(signedHeader(body, now, hookKey), "x"), body},
	}
	for name, c := range refused {
		if _, err := openai.Verify(hookKey, c.header, []byte(c.body), now); !errors.Is(err, openai.ErrUnsigned) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	if _, err := openai.Verify("", signedHeader(body, now, hookKey), []byte(body), now); err == nil {
		t.Error("no hookKey verified a delivery")
	}
}
