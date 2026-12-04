package framewire

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
)

// MailLinkKey is the setting of the 32-byte key, base64, email approval links are sealed with. Unset serves no
// confirm page.
const MailLinkKey = "BAORI_MAIL_LINK_KEY"

type clockFunc func() time.Time

func (c clockFunc) Now() time.Time { return c() }

func mailOf(in Inputs) ([]route, error) {
	encoded := in.Env(MailLinkKey)
	if encoded == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("framewire: %s is not base64: %w", MailLinkKey, err)
	}
	links, err := mailconfirm.NewLinks(key)
	if err != nil {
		return nil, fmt.Errorf("framewire: %s: %w", MailLinkKey, err)
	}
	spent := in.Spent
	if spent == nil {
		spent = mailconfirm.NewMemorySpent(clockFunc(in.Now))
	}
	options := mailconfirm.Options{
		Links: links, Spent: spent, Approvals: in.Store, Answers: in.Answers,
		People: in.People, Clock: clockFunc(in.Now), Tokens: in.Tokens, Logger: in.Logger,
	}
	if in.Gate != nil {
		options.Gate = in.Gate
	}
	page := mailconfirm.New(options)
	return []route{{mailconfirm.Prefix, func(Server) http.Handler { return page }}}, nil
}
