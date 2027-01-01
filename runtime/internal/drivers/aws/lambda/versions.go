package lambda

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/release"
)

// Version is one published version of the function and the image digest it was published for.
type Version struct {
	Version     string `json:"Version"`
	Description string `json:"Description"`
}

// Release points the function at a new image and publishes it as a version described by the digest. Publishing the
// same image again gives the version it already has, so a retried release makes one version.
func (c Client) Release(ctx context.Context, name, imageURI, digest string) (string, error) {
	versions, err := c.Versions(ctx, name)
	if err != nil {
		return "", err
	}
	for _, held := range versions {
		if held.Description == digest && held.Version != "$LATEST" {
			return held.Version, nil
		}
	}
	if err := c.rest(ctx, http.MethodPut, functions+name+"/code", nil, map[string]any{"ImageUri": imageURI},
		nil); err != nil {
		return "", err
	}
	if err := c.nameRelease(ctx, name, digest); err != nil {
		return "", err
	}
	var published Version
	err = c.rest(ctx, http.MethodPost, functions+name+"/versions", nil, map[string]string{"Description": digest},
		&published)
	return published.Version, err
}

// nameRelease puts the release digest among the function's settings, which AWS replaces as a whole, so the version
// published next keeps every other setting and says which release it is. Settings AWS cannot read back are left alone
// and the release stops.
func (c Client) nameRelease(ctx context.Context, name, digest string) error {
	function, err := c.Settled(ctx, name)
	if err != nil {
		return err
	}
	if function.Settings.Error != nil {
		return fmt.Errorf("the settings of the function %s cannot be read back (%s), so the release was not published", name,
			function.Settings.Error.Code)
	}
	variables := map[string]string{}
	maps.Copy(variables, function.Settings.Variables)
	variables[release.DigestSetting] = digest
	if err := c.rest(ctx, http.MethodPut, functions+name+"/configuration", nil,
		map[string]any{"Environment": map[string]any{"Variables": variables}}, nil); err != nil {
		return err
	}
	_, err = c.Settled(ctx, name)
	return err
}

// Versions lists the function's versions, oldest first, every page of them: AWS gives 50 at most in one.
func (c Client) Versions(ctx context.Context, name string) ([]Version, error) {
	all, query := []Version{}, url.Values{}
	for {
		var listed struct {
			Versions []Version `json:"Versions"`
			Next     string    `json:"NextMarker"`
		}
		if err := c.rest(ctx, http.MethodGet, functions+name+"/versions", query, nil, &listed); err != nil {
			return nil, err
		}
		all = append(all, listed.Versions...)
		if listed.Next == "" {
			return all, nil
		}
		query = url.Values{"Marker": {listed.Next}}
	}
}

// Point sets the live alias to the version, creating the alias the first time.
func (c Client) Point(ctx context.Context, name, version string) error {
	err := c.rest(ctx, http.MethodPost, functions+name+"/aliases", nil,
		map[string]string{"Name": Alias, "FunctionVersion": version}, nil)
	if !call.Is(err, conflict) {
		return err
	}
	return c.rest(ctx, http.MethodPut, functions+name+"/aliases/"+Alias, nil,
		map[string]string{"FunctionVersion": version}, nil)
}

// Pointed gives the version the live alias points at, or empty when there is no alias yet.
func (c Client) Pointed(ctx context.Context, name string) (string, error) {
	var alias struct {
		Version string `json:"FunctionVersion"`
	}
	err := c.rest(ctx, http.MethodGet, functions+name+"/aliases/"+Alias, nil, nil, &alias)
	if call.Is(err, notFound) || call.IsStatus(err, http.StatusNotFound) {
		return "", nil
	}
	return alias.Version, err
}

// Describe writes the live alias's description, which AWS keeps apart from every version.
func (c Client) Describe(ctx context.Context, name, words string) error {
	return c.rest(ctx, http.MethodPut, functions+name+"/aliases/"+Alias, nil, map[string]string{"Description": words}, nil)
}

// Described gives the live alias's description.
func (c Client) Described(ctx context.Context, name string) (string, error) {
	var alias struct {
		Description string `json:"Description"`
	}
	err := c.rest(ctx, http.MethodGet, functions+name+"/aliases/"+Alias, nil, nil, &alias)
	return alias.Description, err
}

// The settings the function address of the live alias always has: only callers signed with IAM, answers streamed.
const (
	authIAM   = "AWS_IAM"
	streaming = "RESPONSE_STREAM"
)

// Address gives the function address of the live alias with response streaming, signed with IAM, creating it once. An
// address that already exists with another sign-in or another invoke mode is set back to IAM and streaming, never
// reused as it is.
func (c Client) Address(ctx context.Context, name string) (string, error) {
	path, query := "/2021-10-31/functions/"+name+"/url", url.Values{fieldQualifier: {Alias}}
	settings := map[string]string{"AuthType": authIAM, "InvokeMode": streaming}
	var address struct {
		URL  string `json:"FunctionUrl"`
		Auth string `json:"AuthType"`
		Mode string `json:"InvokeMode"`
	}
	err := c.rest(ctx, http.MethodPost, path, query, settings, &address)
	if !call.Is(err, conflict) {
		return address.URL, err
	}
	if err := c.rest(ctx, http.MethodGet, path, query, nil, &address); err != nil {
		return "", err
	}
	if address.Auth == authIAM && address.Mode == streaming {
		return address.URL, nil
	}
	err = c.rest(ctx, http.MethodPut, path, query, settings, &address)
	return address.URL, err
}

// Allow lets a service invoke the live alias from the source ARN, once under the statement id.
func (c Client) Allow(ctx context.Context, name, statement, principal, source string) error {
	err := c.rest(ctx, http.MethodPost, functions+name+"/policy", url.Values{fieldQualifier: {Alias}}, map[string]string{
		"StatementId": statement, fieldAction: "lambda:InvokeFunction", "Principal": principal, "SourceArn": source,
	}, nil)
	if call.Is(err, conflict) {
		return nil
	}
	return err
}

// Tell hands the live alias a payload and does not wait for its answer. AWS keeps it and sends it twice more, after one
// and after two minutes, when the function answers with an error.
func (c Client) Tell(ctx context.Context, name string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("writing the payload for %s: %w", name, err)
	}
	_, err = c.Call.Do(ctx, call.Request{
		Method: http.MethodPost, Path: functions + name + "/invocations", Query: url.Values{fieldQualifier: {Alias}},
		Header: http.Header{"X-Amz-Invocation-Type": {"Event"}}, Body: body,
	})
	return err
}

// Invoke calls the live alias with the payload and gives its answer; an answer the function marked as an error fails.
func (c Client) Invoke(ctx context.Context, name string, payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("writing the payload for %s: %w", name, err)
	}
	answer, err := c.Call.Do(ctx, call.Request{
		Method: http.MethodPost, Path: functions + name + "/invocations",
		Query: url.Values{fieldQualifier: {Alias}}, Body: body,
	})
	if err != nil {
		return nil, err
	}
	if failed := answer.Header.Get("X-Amz-Function-Error"); failed != "" {
		return nil, fmt.Errorf("the function %s answered with an %s error", name, failed)
	}
	return answer.Body, nil
}
