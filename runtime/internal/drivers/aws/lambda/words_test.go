package lambda_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

func TestTheLiveAliasKeepsWordsApartFromItsVersion(t *testing.T) {
	alias := fn + "/aliases/live"
	fake, client := serve(t, map[string][]reply{
		"GET " + alias: {{status: 200, body: `{"FunctionVersion":"4","Description":"before it 40"}`}, {status: 403}},
	})
	c := lambda.Client{Call: client}
	if err := c.Describe(t.Context(), "f", "before it 40"); err != nil ||
		fake.bodies["PUT "+alias][0] != `{"Description":"before it 40"}` {
		t.Fatalf("the words were written as %v: %v", fake.bodies["PUT "+alias], err)
	}
	if words, err := c.Described(t.Context(), "f"); err != nil || words != "before it 40" {
		t.Fatalf("the words read %q: %v", words, err)
	}
	if _, err := c.Described(t.Context(), "f"); err == nil {
		t.Fatal("a refused read went unnoticed")
	}
}
