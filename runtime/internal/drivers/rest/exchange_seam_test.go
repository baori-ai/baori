package rest_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

// A token exchange whose token host is not local in a test run is refused naming the endpoint key to set, as every
// other call is, and not as an answer that cannot be read.
//
// @obligation AC-2
func TestAC2ATokenExchangeOnAHostThatIsNotLocalNamesTheEndpointKeyToSet(t *testing.T) {
	client := &rest.Client{Provider: provider, Base: "https://login.microsoftonline.com", EndpointKey: "BAORI_X_LOGIN"}
	_, err := client.Exchange(context.Background(), "/tenant/oauth2/v2.0/token", url.Values{})
	if !errors.Is(err, rest.ErrNotLocal) || !strings.Contains(err.Error(), "BAORI_X_LOGIN") {
		t.Fatalf("got %v, want ErrNotLocal naming the endpoint key", err)
	}
}
