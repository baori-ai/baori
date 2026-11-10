package spend_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

func write(t *testing.T, path string, entries ...store.SpendEntry) {
	t.Helper()
	data := []byte{}
	for _, e := range entries {
		if e.Format == 0 {
			e.Format = store.SpendFormat
		}
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, line...), '\n')
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
