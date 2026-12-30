package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/miekg/pkcs11"
)

const (
	releaseType = "application/vnd.baori.release.v1+json"
	failed      = "device-failed"
	locked      = "locked"
	hardware    = "hardware-key"
	unread      = "bad-request"
	refused     = "payload-refused"
	late        = "timed-out"
	none        = "no-key"
	publicLine  = `{"protocol":1,"op":"public-key"}`
)

func paeOf(kind, body string) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(kind), kind, len(body), body)
}

func signLine(id string) string {
	pae := base64.StdEncoding.EncodeToString(paeOf(releaseType, "{}"))
	return fmt.Sprintf(`{"protocol":1,"op":"sign","key_id":%q,"payload_type":%q,"pae_base64":%q}`, id, releaseType, pae)
}

// windowThat is a PIN window whose program is a script: it greets, says OK to each command and answers GETPIN.
func windowThat(t *testing.T, answers string) pinWindow {
	t.Helper()
	program := filepath.Join(t.TempDir(), "pinentry")
	text := "#!/bin/sh\necho 'OK ready'\nwhile read -r word rest; do\n" +
		"case $word in GETPIN) " + answers + ";; *) echo OK;; esac\ndone\n"
	if err := os.WriteFile(program, []byte(text), 0o700); err != nil { //nolint:gosec // A script has to run.
		t.Fatal(err)
	}
	return pinWindow{program: program, env: func(name string) string {
		if name == "DISPLAY" {
			return ":0"
		}
		return ""
	}}
}

func gives(pin string) string { return "echo 'D " + pin + "'; echo OK" }

func keyWith(t *testing.T, answers string, tokens ...*token) (*pivKey, *fakeLibrary) {
	t.Helper()
	fake := &fakeLibrary{tokens: tokens, fails: map[string]error{}}
	return &pivKey{
		load:      func() (library, error) { return fake, nil },
		window:    windowThat(t, answers),
		keyStore:  hardware,
		fidoOnly:  func() bool { return false },
		acceptsHW: func(flags uint) bool { return flags&pkcs11.CKF_HW_SLOT != 0 },
	}, fake
}

func asked(t *testing.T, device keyDevice, line string, within time.Duration) map[string]any {
	t.Helper()
	var out, said bytes.Buffer
	if code := run(nil, strings.NewReader(line+"\n"), &out, &said, device, within); code != 0 || said.Len() > 0 {
		t.Fatalf("exit %d, stderr %q", code, said.String())
	}
	if strings.Contains(out.String(), rightPIN) || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("reply %q", out.String())
	}
	var reply map[string]any
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	return reply
}

func idOf(t *testing.T, device keyDevice) string {
	t.Helper()
	id, ok := asked(t, device, publicLine, time.Minute)["key_id"].(string)
	if !ok {
		t.Fatal("no key id")
	}
	return id
}

func TestAC118ARawSignatureIsGivenAsDERAndTheSlotGetsThePINAgainWhenItAsks(t *testing.T) {
	for _, alwaysAsks := range []bool{false, true} {
		one := newToken(t)
		one.alwaysAsks = alwaysAsks
		device, _ := keyWith(t, gives(rightPIN), one)
		reply := asked(t, device, signLine(idOf(t, device)), time.Minute)
		text, _ := reply["signature_base64"].(string)
		signature, err := base64.StdEncoding.DecodeString(text)
		digest := sha256.Sum256(paeOf(releaseType, "{}"))
		if err != nil || !ecdsa.VerifyASN1(&one.key.PublicKey, digest[:], signature) {
			t.Fatalf("reply %v", reply)
		}
		want := []uint{pkcs11.CKU_USER}
		if alwaysAsks {
			want = append(want, pkcs11.CKU_CONTEXT_SPECIFIC)
		}
		if !slices.Equal(one.logins, want) || reply["store"] != "hardware-key" {
			t.Fatalf("logins %v, reply %v", one.logins, reply)
		}
	}
}

func TestAC118ThePINIsNotAskedWithNoDisplayOrOneTryLeft(t *testing.T) {
	cases := map[string]struct {
		flags   uint
		display string
		says    string
	}{
		"no display":   {present, "", "desktop session"},
		"one try left": {present | pkcs11.CKF_USER_PIN_FINAL_TRY, ":0", "Give the right PIN once"},
		"locked":       {present | pkcs11.CKF_USER_PIN_LOCKED, ":0", locked},
	}
	for name, one := range cases {
		held := newToken(t)
		held.flags = one.flags
		device, _ := keyWith(t, gives(rightPIN), held)
		device.window.program = "/nonexistent/asked"
		device.window.env = func(string) string { return one.display }
		from := time.Now()
		reply := asked(t, device, signLine(idOf(t, device)), time.Minute)
		sentence, _ := reply["sentence"].(string)
		if reply["code"] != failed || !strings.Contains(sentence, one.says) {
			t.Fatalf("%s: %v", name, reply)
		}
		if time.Since(from) > time.Second || len(held.logins) > 0 {
			t.Fatalf("%s: took %s, logins %v", name, time.Since(from), held.logins)
		}
	}
}

type refusedCase struct {
	change  func(one *token)
	answers string
	code    string
	says    string
}

func windowCases() map[string]refusedCase {
	return map[string]refusedCase{
		"wrong PIN":     {nil, gives("111111"), failed, "not the PIN"},
		"no PIN":        {nil, "echo OK", "cancelled", ""},
		"cancel":        {nil, "echo 'ERR 83886179 cancelled'", "cancelled", ""},
		"window's time": {nil, "echo 'ERR 83886142 timeout'", late, ""},
		"window fails":  {nil, "echo 'ERR what'", failed, "could not open"},
		"window dies":   {nil, "exit 1", failed, "closed"},
		"not readable":  {nil, "echo 'D %zz'", failed, "cannot be read"},
	}
}

func keyCases() map[string]refusedCase {
	return map[string]refusedCase{
		"no touch": {
			func(one *token) { one.touch = []byte{1} }, gives(rightPIN), failed, "without a touch",
		},
		"public key alone": {func(one *token) { one.publicOnly = true }, gives(rightPIN), none, "no private key"},
		"short signature": {
			func(one *token) { one.signs = func([]byte) ([]byte, error) { return []byte{1}, nil } },
			gives(rightPIN), failed, "cannot be read",
		},
		"another key signs": {
			func(one *token) { one.signs = func([]byte) ([]byte, error) { return make([]byte, 64), nil } },
			gives(rightPIN), failed, "another key",
		},
		"nobody touches": {
			func(one *token) {
				one.signs = func([]byte) ([]byte, error) { return nil, pkcs11.Error(pkcs11.CKR_FUNCTION_FAILED) }
			},
			gives(rightPIN), failed, "Touch it",
		},
		"locked by now": {
			func(one *token) {
				one.signs = func([]byte) ([]byte, error) { return nil, pkcs11.Error(pkcs11.CKR_PIN_LOCKED) }
			},
			gives(rightPIN), failed, locked,
		},
	}
}

func TestAC118WhatTheKeyOrThePINWindowRefusesHasItsCode(t *testing.T) {
	cases := windowCases()
	maps.Copy(cases, keyCases())
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			held := newToken(t)
			if one.change != nil {
				one.change(held)
			}
			device, _ := keyWith(t, one.answers, held)
			reply := asked(t, device, signLine(idOf(t, device)), time.Minute)
			sentence, _ := reply["sentence"].(string)
			if reply["code"] != one.code || !strings.Contains(sentence, one.says) {
				t.Fatalf("%v", reply)
			}
		})
	}
}

func TestAC118ALibraryThatNeverAnswersOrAWindowLeftOpenIsTimedOut(t *testing.T) {
	stuck := newToken(t)
	stuck.signs = func([]byte) ([]byte, error) { select {} }
	device, _ := keyWith(t, gives(rightPIN), stuck)
	if reply := asked(t, device, signLine(idOf(t, device)), 300*time.Millisecond); reply["code"] != late {
		t.Fatalf("%v", reply)
	}
	open, _ := keyWith(t, "exec sleep 20", newToken(t))
	if reply := asked(t, open, signLine(idOf(t, open)), 300*time.Millisecond); reply["code"] != late {
		t.Fatalf("%v", reply)
	}
}

func TestAC118OnlyOneHardwareKeyWithPIVIsUsed(t *testing.T) {
	software, blank, other := newToken(t), newToken(t), newToken(t)
	software.slotFlags = 0
	blank.flags = 0
	other.curve = []int{1, 3, 132, 0, 34}
	fido := "FIDO2 only"
	cases := map[string]struct {
		tokens []*token
		fido   bool
		code   string
		says   string
	}{
		"none":            {nil, false, failed, "No hardware key"},
		"software":        {[]*token{software}, false, failed, "No hardware key"},
		"not set up":      {[]*token{blank}, true, failed, fido},
		"FIDO2 only":      {nil, true, failed, fido},
		"no key made":     {[]*token{{flags: present, slotFlags: pkcs11.CKF_HW_SLOT}}, false, none, ""},
		"another curve":   {[]*token{other}, false, none, "P-256"},
		"two at the desk": {[]*token{newToken(t), newToken(t)}, false, failed, "More than one"},
	}
	for name, one := range cases {
		device, _ := keyWith(t, "exit 1", one.tokens...)
		device.fidoOnly = func() bool { return one.fido }
		reply := asked(t, device, publicLine, time.Minute)
		sentence, _ := reply["sentence"].(string)
		if reply["code"] != one.code || !strings.Contains(sentence, one.says) {
			t.Fatalf("%s: %v", name, reply)
		}
	}
}

func TestAC118ALibraryThatFailsIsNoCrashAndSaysNothingOfItsOwn(t *testing.T) {
	steps := []string{
		"Initialize", "GetSlotList", "GetSlotInfo", "GetTokenInfo", "OpenSession", "FindObjectsInit", "FindObjects",
		"FindObjectsFinal", "GetAttributeValue", "Login", "SignInit",
	}
	for _, step := range steps {
		device, fake := keyWith(t, gives(rightPIN), newToken(t))
		id := idOf(t, device)
		fake.fails[step] = errors.New("secret " + step)
		reply := asked(t, device, signLine(id), time.Minute)
		if reply["ok"] == true || strings.Contains(fmt.Sprint(reply), "secret") {
			t.Fatalf("%s: %v", step, reply)
		}
	}
	device, _ := keyWith(t, "exit 1")
	device.load = func() (library, error) { return loaded("/nonexistent/library.so") }
	if reply := asked(t, device, publicLine, time.Minute); reply["code"] != failed {
		t.Fatalf("%v", reply)
	}
}
