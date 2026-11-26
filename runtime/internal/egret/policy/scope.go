package policy

import (
	"crypto"
	"crypto/x509"
	"regexp"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy/ciidentity"
)

// The C10 chain codes of the shape rules.
const (
	codeStrictWithoutPresence = "policy-strict-without-presence"
	codePresenceKeysShort     = "policy-presence-keys-short"
	codePersonUnbound         = "policy-person-unbound"
	codeWebmailDomain         = "policy-webmail-domain"
)

// personPattern is a pseudonymous person id: an uppercase ULID, compared case-insensitively.
const personPattern = `^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$`

// Check holds a policy to the shape rules every policy keeps, whoever signed it: each key belongs to a pseudonymous
// person and has one key_id, the digest of its own public key, and no public key is listed twice (rule 3), a strict
// key needs presence (rule 5), signers_required never exceeds the presence keys that could sign (rule 6), CI
// identities are test-scoped and matched on stable ids (rules 2, 11 and 18), and no environment reaches a whole public
// webmail domain (rule 12).
func Check(policy contract.TrustPolicy) error {
	for _, rule := range []func(contract.TrustPolicy) error{
		checkPeople, checkBound, checkStrictPresence, checkPresenceCount, ciidentity.Check, checkWebmail,
	} {
		if err := rule(policy); err != nil {
			return err
		}
	}
	return nil
}

func checkPeople(policy contract.TrustPolicy) error {
	person := regexp.MustCompile(personPattern)
	var seen []contract.Digest
	for _, key := range policy.Keys {
		if !person.MatchString(string(key.Person)) || slices.Contains(seen, key.KeyID) {
			return chain.Refuse(codePersonUnbound)
		}
		seen = append(seen, key.KeyID)
	}
	return nil
}

// checkBound refuses a key whose key_id is not the digest of its public key, and one public key listed twice under
// any key ids, so one device never counts as two signers or two people.
func checkBound(policy contract.TrustPolicy) error {
	var seen []any
	for _, key := range policy.Keys {
		der, ok := chain.BoundKey(key)
		if !ok {
			return chain.Refuse(codePersonUnbound)
		}
		public, err := x509.ParsePKIXPublicKey(der)
		if err != nil || slices.ContainsFunc(seen, func(held any) bool { return samePublic(held, public) }) {
			return chain.Refuse(codePersonUnbound)
		}
		seen = append(seen, public)
	}
	return nil
}

// samePublic reports whether two parsed public keys are the same key, whatever bytes encoded them.
func samePublic(a, b any) bool {
	equal, ok := a.(interface{ Equal(x crypto.PublicKey) bool })
	return ok && equal.Equal(b)
}

// SamePerson reports whether two pseudonymous person ids name the same person: ids are ULIDs, compared
// case-insensitively.
func SamePerson(a, b string) bool {
	return strings.EqualFold(a, b)
}

func checkStrictPresence(policy contract.TrustPolicy) error {
	if slices.ContainsFunc(policy.Keys, func(key contract.TrustPolicyKeysItem) bool {
		return isStrict(key) && !key.Presence
	}) {
		return chain.Refuse(codeStrictWithoutPresence)
	}
	return nil
}

// checkPresenceCount refuses a policy that asks for more signatures than it holds presence keys, which could never
// sign the next one.
func checkPresenceCount(policy contract.TrustPolicy) error {
	presence := 0
	for _, key := range policy.Keys {
		if key.Presence {
			presence++
		}
	}
	if int64(presence) < policy.SignersRequired {
		return chain.Refuse(codePresenceKeysShort)
	}
	return nil
}

func checkWebmail(policy contract.TrustPolicy) error {
	webmail := Webmail()
	for _, environment := range policy.Environments {
		if slices.ContainsFunc(environment.Reach.Domains, func(domain string) bool {
			return slices.Contains(webmail, strings.ToLower(domain))
		}) {
			return chain.Refuse(codeWebmailDomain)
		}
	}
	return nil
}

// Webmail lists the public webmail domains shipped with the connector, which an environment may reach by single
// address but never as a whole domain.
func Webmail() []string {
	return []string{
		"126.com", "163.com", "aol.com", "fastmail.com", "gmail.com", "gmx.com", "gmx.de", "gmx.net", "googlemail.com",
		"hey.com", "hotmail.co.uk", "hotmail.com", "hotmail.de", "hotmail.fr", "hotmail.nl", "icloud.com", "live.com",
		"live.nl", "mac.com", "mail.com", "mail.ru", "me.com", "msn.com", "outlook.com", "outlook.de", "outlook.fr",
		"outlook.nl", "proton.me", "protonmail.com", "qq.com", "tutanota.com", "web.de", "yahoo.co.uk", "yahoo.com",
		"yahoo.de", "yahoo.fr", "yandex.com", "yandex.ru", "ymail.com", "zoho.com",
	}
}
