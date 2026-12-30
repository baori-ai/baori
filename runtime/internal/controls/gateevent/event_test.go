package gateevent_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
)

func TestAnEventReadsBackAsItWasMadeAndAnyOtherIsRefused(t *testing.T) {
	at := time.Date(2026, 12, 30, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	made := gateevent.New(gateevent.ReleaseStop, gateevent.SignerPerson, "P-1", at)
	raw, err := json.Marshal(made)
	if err != nil {
		t.Fatal(err)
	}
	if read, err := gateevent.Read(raw); err != nil || read != made || read.At != "2026-12-30T09:00:00Z" {
		t.Fatalf("got %+v, %v, want %+v", read, err, made)
	}
	for name, change := range map[string][2]string{
		"another mark":      {`"control",`, `"wake",`},
		"unknown control":   {gateevent.ReleaseStop, "running.remove"},
		"release by Egret":  {`"person"`, `"egret"`},
		"no such signer":    {`"person"`, `"guest"`},
		"nobody":            {`"P-1"`, `""`},
		"a long name":       {`P-1`, strings.Repeat("x", 201)},
		"days of a release": {`"P-1"`, `"P-1","run_folder_days":20`},
		"no time":           {`2026-12-30T09:00:00Z`, `today`},
		"more after it":     {`Z"}`, `Z"} {}`},
		"cut short":         {`Z"}`, `Z"`},
	} {
		text := strings.Replace(string(raw), change[0], change[1], 1)
		if _, err := gateevent.Read([]byte(text)); text == string(raw) || !errors.Is(err, gateevent.ErrRefused) {
			t.Errorf("%s: %s gave %v, want it refused", name, text, err)
		}
	}
}
