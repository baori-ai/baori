package call

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
)

// formType is the body type of an AWS Query API call.
const formType = "application/x-www-form-urlencoded; charset=utf-8"

// Query sends one AWS Query API call, the form values at the API version, and reads its XML answer into out, when out
// is not nil. The error names the action, never a value sent.
func (c *Client) Query(ctx context.Context, version string, values url.Values, out any) error {
	values.Set("Version", version)
	header := http.Header{}
	header.Set("Content-Type", formType)
	answer, err := c.Do(ctx, Request{
		Method: http.MethodPost, Path: "/", Header: header, Body: []byte(values.Encode()),
	})
	if err != nil || out == nil {
		return err
	}
	if err := xml.Unmarshal(answer.Body, out); err != nil {
		return fmt.Errorf("the answer to %s is not the XML expected: %w", values.Get("Action"), err)
	}
	return nil
}
