package main

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAC118ALineThatIsNoRequestIsRefusedBeforeAKeyIsTouched(t *testing.T) {
	id := "sha256:" + strings.Repeat("0", 64)
	right := signLine(id)
	other := func(pae string) string {
		from := base64.StdEncoding.EncodeToString(paeOf(releaseType, "{}"))
		return strings.Replace(right, from, base64.StdEncoding.EncodeToString([]byte(pae)), 1)
	}
	lines := map[string]string{
		"":                                      unread,
		"[]":                                    unread,
		right + "\n" + right:                    unread,
		strings.Repeat(" ", mostBytes+1):        unread,
		strings.Replace(right, ":1,", ":2,", 1): unread,
		strings.Replace(right, `"sign"`, "null", 1):                        unread,
		strings.Replace(right, `"sign"`, `"create"`, 1):                    unread,
		strings.Replace(right, id, "sha256:1", 1):                          unread,
		strings.Replace(right, `"op"`, `"pin":"1","op"`, 1):                unread,
		strings.Replace(right, `"pae_base64":"`, `"pae_base64":"*`, 1):     unread,
		strings.Replace(right, `"payload_type":"`, `"payload_type":"x`, 1): refused,
		other("DSSEv1 3 abc"):                                              refused,
		other("DSSEv1 x abc 0 "):                                           refused,
	}
	for line, code := range lines {
		if reply := asked(t, untouchable{}, line, time.Second); reply["code"] != code {
			t.Fatalf("%.80q: %v", line, reply)
		}
	}
}

// untouchable is a device that no refused line may reach.
type untouchable struct{ keyDevice }

func (untouchable) held(string) (heldKey, error) { return heldKey{}, errors.New("the key was touched") }

type brokenPipe struct{}

func (brokenPipe) Read([]byte) (int, error)  { return 0, errors.New("broken") }
func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("broken") }

func TestAC118AReplyNobodyReadsIsTheOnlyRunThatFails(t *testing.T) {
	if code := run(nil, brokenPipe{}, brokenPipe{}, brokenPipe{}, untouchable{}, time.Second); code != 1 {
		t.Fatalf("exit %d", code)
	}
}

func TestAC118TheReleaseDeviceNeedsItsSettingsAndHardware(t *testing.T) {
	device, within := installedDevice()
	key, ok := device.(*pivKey)
	if !ok || within != 55*time.Second || key.store() != hardware || key.window.program != "/usr/bin/pinentry" {
		t.Fatalf("%+v", device)
	}
	if key.acceptsHW(0) {
		t.Fatal("a slot that is no hardware was taken")
	}
	key.window.program = "/nonexistent/pinentry"
	key.window.env = func(string) string { return ":0" }
	if _, err := key.window.ask(t.Context(), "sign"); err == nil || !strings.Contains(err.Error(), "Install pinentry") {
		t.Fatalf("%v", err)
	}
	if _, err := key.load(); err != nil && refusalFor(err).code != failed {
		t.Fatalf("%v", err)
	}
	_ = key.fidoOnly()
}
