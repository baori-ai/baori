// Command connector runs the outbound-only Egret control-plane connector on the server path. It enrols with the code
// and document key from its environment, syncs observed state to Egret over HTTPS on the interval Egret sets, and keeps
// the in-process server-path timers: it reads time through the engine clock seam and arms no outside wake. It uses the
// standard library and the connector package alone.
package main

import (
	"fmt"
	"os"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

func main() {
	if err := egret.Serve(os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
