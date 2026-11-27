package runlog

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// secretFields are the parts of a field name that mark its value a secret, compared lowercased with - and _ taken
// out, so api_key, X-Api-Key and apiKey all match.
func secretFields() []string {
	return []string{
		"password", "passwd", "secret", "token", "apikey", "authorization", "cookie", "privatekey", "signature",
		"credential", "session",
	}
}

// cleaner cleans one step before it is written: the secrets it knows are withheld by value everywhere, secret fields
// by name in an answer, and the answer is kept only in the test environment.
type cleaner struct {
	environment string
	secrets     []string
}

// clean gives the entry the store may write.
func (c cleaner) clean(step Step) entry {
	out := entry{
		Step:    c.name(step.Step),
		Code:    c.code(step.Code),
		TraceID: traceOf(step.TraceID),
		At:      step.At.UTC(),
	}
	if c.environment == TestEnvironment && step.Answer != nil {
		out.Answer = trim(c.withhold(textOf(step.Answer), Withheld), MaxAnswer)
	}
	return out
}

// name is a step name as the contract allows it, with any secret withheld first.
func (c cleaner) name(step string) string {
	name := keepOnly(c.withhold(step, withheldName), func(r rune) bool {
		return isAlnum(r) || strings.ContainsRune("_./:-", r)
	}, '-')
	name = truncate(name, maxStepName)
	if name == "" {
		return "step"
	}
	return name
}

// code is a code as the contract allows it: lowercase letters, digits and hyphens, starting with a letter or digit;
// an empty code is ok.
func (c cleaner) code(code string) string {
	code = strings.ToLower(c.withhold(strings.TrimSpace(code), withheldName))
	code = keepOnly(code, func(r rune) bool { return r == '-' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') }, '-')
	code = strings.TrimLeft(truncate(code, maxCode), "-")
	if code == "" {
		return codeOK
	}
	return code
}

// withhold replaces every secret value by the mark, as it is and as JSON writes it inside a string, the runfolder
// rule (B20).
func (c cleaner) withhold(text, mark string) string {
	data := []byte(text)
	for _, value := range c.secrets {
		if value == "" {
			continue
		}
		data = bytes.ReplaceAll(data, []byte(value), []byte(mark))
		quoted, _ := json.Marshal(value)
		if inner := quoted[1 : len(quoted)-1]; !bytes.Equal(inner, []byte(value)) {
			data = bytes.ReplaceAll(data, inner, []byte(mark))
		}
	}
	return string(data)
}

// textOf is an answer as text: a string as it is, JSON text with its secret fields withheld, and any other value as
// JSON with its secret fields withheld.
func textOf(answer any) string {
	if text, ok := answer.(string); ok {
		var decoded any
		if json.Unmarshal([]byte(text), &decoded) != nil {
			return text
		}
		answer = decoded
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return ""
	}
	var decoded any
	if json.Unmarshal(raw, &decoded) != nil {
		return string(raw)
	}
	raw, _ = json.Marshal(withholdFields(decoded))
	return string(raw)
}

// withholdFields replaces the value of every secret field, at any depth.
func withholdFields(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, inner := range typed {
			if isSecretField(key) {
				typed[key] = Withheld
				continue
			}
			typed[key] = withholdFields(inner)
		}
	case []any:
		for i, inner := range typed {
			typed[i] = withholdFields(inner)
		}
	}
	return value
}

func isSecretField(key string) bool {
	folded := strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(key))
	for _, part := range secretFields() {
		if strings.Contains(folded, part) {
			return true
		}
	}
	return false
}

// trim cuts text at n characters, never inside one.
func trim(text string, n int) string {
	text = strings.ToValidUTF8(text, "")
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	runes := []rune(text)
	return string(runes[:n])
}

// traceOf is a W3C trace id as the contract reads it, or the empty trace.
func traceOf(trace string) string {
	trace = strings.ToLower(trace)
	if tracePattern.MatchString(trace) {
		return trace
	}
	return emptyTrace
}
