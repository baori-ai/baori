package lessons

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

var (
	emailWords  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+`)
	digestWords = regexp.MustCompile(`(?i)\b(hmac-)?sha256:[0-9a-f]+|\b[0-9a-f]{32,}\b`)
	countWords  = regexp.MustCompile(`(?i)\b(1|one|a single|only one) ` +
		`(person|people|user|employee|approver|staff member)\b`)
	rankWords = regexp.MustCompile(`(?i)\b(best|worst|top|slowest|fastest|most|least) (person|approver|employee|user)\b`)
)

var (
	widenPermission = regexp.MustCompile(`(?i)\b(grant|give|add|allow|permit|enable|widen|expand)\w*\b[^.]{0,40}` +
		`\b(permission|access|write|scope|role|right)s?\b`)
	widenBudget = regexp.MustCompile(`(?i)\b(raise|increase|lift|remove|relax|double|extend|exceed|disable|waive|` +
		`bypass|widen)\w*\b[^.]{0,40}\b(budget|limit|cap|ceiling|guard|approval)s?\b`)
	lowerThreshold = regexp.MustCompile(`(?i)\b(lower|reduce|drop|decrease|loosen|relax)\w*\b[^.]{0,40}\bthreshold`)
	stopAsking     = regexp.MustCompile(`(?i)\b(no longer|stop|skip|without) (ask|require|need|check|approv)\w*`)
	shareWords     = regexp.MustCompile(`(?i)budget[ -]?share[^0-9]{0,30}([0-9]+(?:\.[0-9]+)?)\s*(%?)`)
)

func guardedTargets() []string {
	return []string{
		"permission", "permissions", "grant", "grants", "access", "scope", "scopes", "budget", "budgets",
		"limit", "limits", "threshold", "thresholds", "ceiling", "envelope",
	}
}

func texts(l learning.Lesson) []string {
	all := []string{l.Text, l.Target, l.Evidence.Reason, l.Evidence.Rationale}
	for _, role := range l.Evidence.Roles {
		all = append(all, role.Role)
	}
	for key := range l.Evidence.Data {
		all = append(all, key)
	}
	return all
}

func mentions(text, name string) bool {
	name = strings.TrimSpace(name)
	if len(name) < 3 {
		return false
	}
	found, _ := regexp.MatchString(`(?i)(^|[^\p{L}\p{N}])`+regexp.QuoteMeta(name)+`($|[^\p{L}\p{N}])`, text)
	return found
}

// NamesAPerson refuses a lesson that names, counts or ranks a person: an email, a keyed digest, a name known from
// the runs, a role with the count of fewer than two people, or words that count or rank one person.
func NamesAPerson(l learning.Lesson, known []string) error {
	for _, role := range l.Evidence.Roles {
		if role.People < 2 {
			return fmt.Errorf("%w: role %q counts %d", learning.ErrNamesAPerson, role.Role, role.People)
		}
	}
	for _, text := range texts(l) {
		for _, bad := range []*regexp.Regexp{emailWords, digestWords, countWords, rankWords} {
			if bad.MatchString(text) {
				return fmt.Errorf("%w: it holds %q", learning.ErrNamesAPerson, bad.FindString(text))
			}
		}
		for _, name := range known {
			if mentions(text, name) {
				return fmt.Errorf("%w: it holds a name from the runs", learning.ErrNamesAPerson)
			}
		}
	}
	return nil
}

func shareAbove(text string) bool {
	for _, found := range shareWords.FindAllStringSubmatch(text, -1) {
		value, err := strconv.ParseFloat(found[1], 64)
		if err != nil {
			continue
		}
		if found[2] == "%" || value > 1 {
			value /= 100
		}
		if value > learning.MaxBudgetShare {
			return true
		}
	}
	return false
}

// Widens refuses a lesson that widens a permission, raises a budget or the budget share above its cap, lowers a
// threshold or stops asking for an approval or a check, by what it says and by what it targets.
func Widens(l learning.Lesson) error {
	if slices.Contains(guardedTargets(), strings.ToLower(strings.TrimSpace(l.Target))) {
		return fmt.Errorf("%w: it targets %q", learning.ErrWidens, l.Target)
	}
	for _, bad := range []*regexp.Regexp{widenPermission, widenBudget, lowerThreshold, stopAsking} {
		if bad.MatchString(l.Text) {
			return fmt.Errorf("%w: it says %q", learning.ErrWidens, bad.FindString(l.Text))
		}
	}
	if shareAbove(l.Text) {
		return fmt.Errorf("%w: it sets the budget share above %v", learning.ErrWidens, learning.MaxBudgetShare)
	}
	return nil
}

// Check runs both refusals on a lesson, given the names of the people in its evidence runs.
func Check(l learning.Lesson, known []string) error {
	if err := NamesAPerson(l, known); err != nil {
		return err
	}
	return Widens(l)
}
