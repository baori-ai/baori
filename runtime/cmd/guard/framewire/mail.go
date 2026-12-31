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

// linksOf reads the key and gives what seals the links of approval emails, nil when none is set.
func linksOf(env func(string) string) (*mailconfirm.Links, error) {
	encoded := env(MailLinkKey)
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
	return links, nil
}

func mailOf(in Inputs) ([]route, error) {
	links, err := linksOf(in.Env)
	if links == nil || err != nil {
		return nil, err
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
