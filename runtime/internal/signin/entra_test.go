package signin

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

func TestAC46AnEntraAnswerGrantsEachDeclaredScopeInItsOwnWordsAndOfflineAccessOnlyWithAPermission(t *testing.T) {
	declared := connections.SignIn{
		GrantedScope: connections.ScopeEntra,
		Scopes: []string{
			"offline_access", "Mail.Read", "Mail.Send", "https://graph.microsoft.com/Calendars.Read",
		},
	}
	for granted, want := range map[string]string{
		"https%3A%2F%2Fgraph.microsoft.com%2Fmail.read":  "offline_access Mail.Read",
		"Mail.Read mail.send calendars.read openid":      "offline_access Mail.Read Mail.Send https://graph.microsoft.com/Calendars.Read",
		"openid profile email":                           "",
		"https://graph.microsoft.com/ %ZZ":               "offline_access",
		"https://graph.microsoft.com/Calendars.Read%20x": "offline_access https://graph.microsoft.com/Calendars.Read",
	} {
		if got := grantedOf(declared, granted); got != want {
			t.Errorf("%q gave %q, want %q", granted, got, want)
		}
	}
	if got := grantedOf(connections.SignIn{}, "a b"); got != "a b" {
		t.Errorf("a space reading changed the answer to %q", got)
	}
}
