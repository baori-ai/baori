// The Linux presence helper of Baori. It signs with the P-256 key in the signature slot of a hardware key with PIV,
// through the PKCS#11 library the administrator named, after the person gave the PIN and touched the key.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"
)

// keyDevice holds a P-256 key and uses it once the person confirmed.
type keyDevice interface {
	// store is the name of the key store as the protocol knows it.
	store() string
	// held is the key with the id wanted, or the one key there is when no id is given.
	held(wanted string) (heldKey, error)
	// sign gives the DER signature over the bytes. The reason is shown where the PIN is asked.
	sign(ctx context.Context, key heldKey, signed []byte, reason string) ([]byte, error)
}

const howToMake = `This helper makes no key. Make a P-256 key in the signature slot (9c) of your hardware key with its
maker's own tool, with a touch for every signature, then run baori key:presence.
`

func main() {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		os.Exit(1)
	}
	device, within := installedDevice()
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, device, within))
}

// run is one run of the helper. With no argument it reads one request line and writes one reply line, and ends with 0
// even for a refusal.
func run(arguments []string, in io.Reader, out, said io.Writer, device keyDevice, within time.Duration) int {
	if len(arguments) > 0 {
		_, _ = fmt.Fprint(said, howToMake)
		return 2
	}
	asked, err := readRequest(in)
	var reply map[string]any
	if err == nil {
		reply, err = answerWithin(within, asked, device)
	}
	if err != nil {
		no := refusalFor(err)
		reply = map[string]any{"ok": false, "code": no.code, "sentence": no.sentence}
	}
	if json.NewEncoder(out).Encode(reply) != nil {
		return 1
	}
	return 0
}

type answered struct {
	reply map[string]any
	err   error
}

// answerWithin gives up once the person had the time to confirm. A library that waits for a touch cannot be stopped,
// so the program ends without it.
func answerWithin(within time.Duration, asked request, device keyDevice) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	done := make(chan answered, 1)
	go func() {
		reply, err := answer(ctx, asked, device)
		done <- answered{reply, err}
	}()
	select {
	case got := <-done:
		return got.reply, got.err
	case <-time.After(within + time.Second):
		return nil, timedOut()
	}
}

func answer(ctx context.Context, asked request, device keyDevice) (map[string]any, error) {
	key, err := device.held(asked.keyID)
	if err != nil {
		return nil, err
	}
	reply := map[string]any{"ok": true, "scheme": "ecdsa-p256-sha256", "store": device.store(), "key_id": key.id}
	if asked.bytes == nil {
		reply["public_key_base64"] = base64.StdEncoding.EncodeToString(key.spki)
		return reply, nil
	}
	signature, err := device.sign(ctx, key, asked.bytes, asked.reason)
	if err != nil {
		return nil, err
	}
	reply["signature_base64"] = base64.StdEncoding.EncodeToString(signature)
	return reply, nil
}
