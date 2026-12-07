package compare

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
)

// SettingsOf reads the code version settings of one agent from the payload bytes of a release the road verified.
// settings.CodeSettingsOf is the one the page uses; a test may give another.
type SettingsOf func(payload []byte, agent string) (contract.CodeSettings, *settings.Refusal)

// statusWaiting is the table's word for a setting the runtime does not apply yet.
const statusWaiting = "waiting"

// Label is the plain label of a setting: the table's name for it. A setting the table does not declare, or declares
// with no name, shows its exact name instead, so a setting is never shown with no words.
func Label(key string) string {
	if row, ok := settings.DeclarationOf(key); ok && row.Name != "" {
		return row.Name
	}
	return key
}

// waiting says whether the table still marks a setting waiting: shown, but not changing a run yet.
func waiting(key string) bool {
	row, ok := settings.DeclarationOf(key)
	return ok && row.Status == statusWaiting
}

// settingFacts are the agent settings of one agent of a release. An agent the release does not have, or a payload
// that does not read, gives none.
func settingFacts(read SettingsOf, payload []byte, agent string) []fact {
	code, refusal := read(payload, agent)
	if refusal != nil {
		return nil
	}
	out := make([]fact, 0, len(code.Settings))
	for _, value := range code.Settings {
		key := string(value.Key)
		label := Label(key)
		if value.Target != nil {
			label += " for " + *value.Target
		}
		out = append(out, fact{
			agent: agent, name: key + targetSuffix(value.Target), label: label, value: valueText(value),
			waiting: waiting(key),
		})
	}
	return out
}

// targetSuffix keeps two settings of one key apart by the step or host each is for.
func targetSuffix(target *string) string {
	if target == nil {
		return ""
	}
	return "[" + *target + "]"
}

// places is how many digits follow the point in a currency's amount: most have two, a few have none and a few three.
func places(currency string) int {
	switch currency {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

// moneyText writes an amount in minor units the way a person reads it, such as "USD 12.50".
func moneyText(money contract.Money) string {
	digits := strconv.FormatInt(money.AmountMinor, 10)
	if after := places(money.Currency); after > 0 {
		sign := ""
		if money.AmountMinor < 0 {
			sign, digits = "-", digits[1:]
		}
		digits = sign + wholeAndFraction(digits, after)
	}
	return money.Currency + " " + digits
}

func wholeAndFraction(digits string, places int) string {
	if len(digits) <= places {
		digits = strings.Repeat("0", places-len(digits)+1) + digits
	}
	return digits[:len(digits)-places] + "." + digits[len(digits)-places:]
}

// valueText writes a setting value as a short phrase: money as an amount, a switch as on or off, a list as its sorted
// items and any other value as its own text.
func valueText(value contract.SettingValue) string {
	var money contract.Money
	if json.Unmarshal(value.Value, &money) == nil && money.Currency != "" && strings.Contains(string(value.Value),
		"amount_minor") {
		return moneyText(money)
	}
	var on bool
	if json.Unmarshal(value.Value, &on) == nil {
		if on {
			return "on"
		}
		return "off"
	}
	var list []string
	if json.Unmarshal(value.Value, &list) == nil {
		list = slices.Clone(list)
		slices.Sort(list)
		return strings.Join(list, ", ")
	}
	var text string
	if json.Unmarshal(value.Value, &text) == nil {
		return text
	}
	return fmt.Sprint(strings.TrimSpace(string(value.Value)))
}
