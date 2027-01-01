package vendorwire

import (
	"net/http"
	"testing"
)

func TestAForbiddenAnswerNamesAMissingScopeOrARecordOrNothing(t *testing.T) {
	challenge := http.Header{"Www-Authenticate": {`Bearer error="insufficient_scope"`}}
	for _, one := range []struct {
		name   string
		header http.Header
		body   string
		want   Cause
	}{
		{"the challenge names a scope", challenge, `{}`, MissingScope},
		{"the body names a scope", nil, `{"error":"Missing_Scope"}`, MissingScope},
		{"a scope counts before a record", challenge, `{"message":"no access to it"}`, MissingScope},
		{"the body names a record", nil, `{"message":"Resource Not Accessible by integration"}`, ForbiddenRecord},
		{"the body names nothing", nil, `{"message":"forbidden"}`, NoCause},
	} {
		if got := ForbiddenCause(one.header, []byte(one.body)); got != one.want {
			t.Errorf("%s: the cause was %v, not %v", one.name, got, one.want)
		}
	}
}
