package callback_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/callback"
)

// AC-57: a connection whose webhook secret name would be invalid or shared with another's is refused at start, with
// the sentence that says the fix.
func TestAC57AConnectionWhoseWebhookSecretNameIsInvalidOrSharedIsRefusedAtStart(t *testing.T) {
	t.Run("AC-57: a connection whose webhook secret name is invalid or shared is refused at start", func(t *testing.T) {
		if err := callback.CheckSecretNames([]string{"openai", "anthropic", "open_router"}); err != nil {
			t.Errorf("distinct valid names were refused: %v", err)
		}
		for names, want := range map[string]string{
			"1openai": "rename the connection to start with a letter",
			"open-ai,open_ai": "the model connections open-ai and open_ai would both read their webhook secret as " +
				"OPEN_AI_WEBHOOK_SECRET",
			"OpenAI,openai": "rename one of them",
		} {
			err := callback.CheckSecretNames(strings.Split(names, ","))
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: got %v, want a refusal saying %q", names, err, want)
			}
		}
	})
}
