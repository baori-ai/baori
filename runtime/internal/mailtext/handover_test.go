package mailtext

import (
	"strings"
	"testing"
)

func TestAHandOverEmailNamesTheAgentAndLinksToTheRunAlone(t *testing.T) {
	subject, body := HandOverText(HandOver{
		Agent: "refund", Environment: "production", Runtime: "https://ops.example.com",
		Link: "https://ops.example.com/?run=run_1",
	})
	if subject != "A run was handed to your team in refund, production" ||
		!strings.Contains(body, "\nhttps://ops.example.com/?run=run_1\n") ||
		!strings.Contains(body, "sent by your runtime at https://ops.example.com.") {
		t.Fatalf("the email reads %q:\n%s", subject, body)
	}
}
