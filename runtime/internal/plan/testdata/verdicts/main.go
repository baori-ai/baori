// Command verdicts answers, for the parity test in the repository's root test folder, what plan.Validate says of each
// file it is given. It reads a JSON list of raw file texts on stdin and writes a JSON list of refusal sentences, with an
// empty sentence for a plan the check accepts. It lives under testdata so it is built only by that test.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func main() {
	var files []string
	if err := json.NewDecoder(os.Stdin).Decode(&files); err != nil {
		fmt.Fprintf(os.Stderr, "reading the files: %v\n", err)
		os.Exit(1)
	}
	verdicts := make([]string, 0, len(files))
	for _, file := range files {
		sentence := ""
		if err := plan.Validate([]byte(file)); err != nil {
			sentence = err.Error()
		}
		verdicts = append(verdicts, sentence)
	}
	if err := json.NewEncoder(os.Stdout).Encode(verdicts); err != nil {
		fmt.Fprintf(os.Stderr, "writing the verdicts: %v\n", err)
		os.Exit(1)
	}
}
