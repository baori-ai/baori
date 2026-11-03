package internal

import (
	"fmt"
	"net/http"
)

func Check(r *http.Request) error {
	return fmt.Errorf("host %s is not declared", r.Host)
}
