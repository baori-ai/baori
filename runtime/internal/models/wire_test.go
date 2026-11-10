package models_test

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/models"
)

func TestTheMessageHoldsTheInputAsJSONAndOnARetryTheSchemaError(t *testing.T) {
	first, err := models.Request{Input: map[string]any{"order": 1042}}.Message()
	if err != nil || first != "The input, as JSON:\n{\"order\":1042}" {
		t.Fatalf("first message %q, %v", first, err)
	}
	again, err := models.Request{Input: 1, Quote: "type is missing"}.Message()
	if err != nil || !strings.HasSuffix(again, "did not match the schema: type is missing\nAnswer again, matching it.") {
		t.Fatalf("retry message %q, %v", again, err)
	}
}

func TestAnInputThatIsNotJSONIsNeverSent(t *testing.T) {
	if _, err := (models.Request{Input: math.Inf(1)}).Message(); err == nil {
		t.Fatal("an input with no JSON form was sent")
	}
}

func TestRetryAfterReadsSecondsAndWaitsNoTimeOnAnUnreadableHeader(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"1.5": 1500 * time.Millisecond, "": 0, "soon": 0, "-3": 0,
	} {
		header := http.Header{}
		header.Set("retry-after", value)
		if got := models.RetryAfter(header); got != want {
			t.Errorf("retry-after %q waits %v, want %v", value, got, want)
		}
	}
}

func frames(t *testing.T, stream string, doneAt string) ([]models.Frame, error) {
	t.Helper()
	var seen []models.Frame
	err := models.ReadFrames(strings.NewReader(stream), func(frame models.Frame) (bool, error) {
		seen = append(seen, frame)
		return string(frame.Data) == doneAt, nil
	})
	return seen, err
}

func TestAC31FramesAreReadWithTheirEventNameAndJoinedDataLines(t *testing.T) {
	seen, err := frames(t, ": a comment\n\nevent: delta\ndata: one\ndata: two\nid: 7\n\ndata: [DONE]\n\n", "[DONE]")
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0].Event != "delta" || string(seen[0].Data) != "one\ntwo" || seen[1].Event != "" {
		t.Fatalf("frames %+v", seen)
	}
}

func TestAC32AStreamThatEndsBeforeItsDoneFrameIsBroken(t *testing.T) {
	if _, err := frames(t, "data: one\n\n", "[DONE]"); !errors.Is(err, models.ErrStreamBroken) {
		t.Fatalf("an unfinished stream gave %v", err)
	}
	failing := iotest.ErrReader(errors.New("connection reset"))
	err := models.ReadFrames(failing, func(models.Frame) (bool, error) { return false, nil })
	if !errors.Is(err, models.ErrStreamBroken) || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("a failed read gave %v", err)
	}
}

func TestAC32AFrameTheReaderRefusesStopsTheStreamWithItsError(t *testing.T) {
	refused := errors.New("not JSON")
	err := models.ReadFrames(strings.NewReader("data: x\n\n"), func(models.Frame) (bool, error) { return false, refused })
	if !errors.Is(err, refused) {
		t.Fatalf("a refused frame gave %v", err)
	}
}
