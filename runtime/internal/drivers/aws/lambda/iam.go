package lambda

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// The IAM and STS signing names, hosts and global addresses.
const (
	IAMService = "iam"
	IAMGlobal  = "https://iam.amazonaws.com"
	STSService = "sts"
)

const (
	fieldRole   = "RoleName"
	iamVersion  = "2010-05-08"
	stsVersion  = "2011-06-15"
	entityThere = "EntityAlreadyExists"
	formType    = "application/x-www-form-urlencoded; charset=utf-8"
)

// IAM is the IAM and STS Query API the driver calls for the location's roles and the access check.
type IAM struct {
	IAM *call.Client
	STS *call.Client
}

func query(ctx context.Context, client *call.Client, version string, values url.Values, out any) error {
	values.Set("Version", version)
	header := http.Header{}
	header.Set("Content-Type", formType)
	answer, err := client.Do(ctx, call.Request{
		Method: http.MethodPost, Path: "/", Header: header,
		Body: []byte(values.Encode()),
	})
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := xml.Unmarshal(answer.Body, out); err != nil {
		return fmt.Errorf("the answer to %s is not the XML expected: %w", values.Get(fieldAction), err)
	}
	return nil
}

// Trust is the trust policy that lets one AWS service assume a role.
func Trust(service string) string {
	return `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"` + service +
		`"},"Action":"sts:AssumeRole"}]}`
}

// Role creates a role the service may assume, with the tags and an inline policy, or counts one already there as
// created, and gives its ARN.
func (i IAM) Role(ctx context.Context, name, service, policy string, tags map[string]string) (string, error) {
	values := url.Values{fieldAction: {"CreateRole"}, fieldRole: {name}, "AssumeRolePolicyDocument": {Trust(service)}}
	keys := make([]string, 0, len(tags))
	for key := range tags {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for at, key := range keys {
		member := "Tags.member." + strconv.Itoa(at+1)
		values.Set(member+".Key", key)
		values.Set(member+".Value", tags[key])
	}
	var created struct {
		ARN string `xml:"CreateRoleResult>Role>Arn"`
	}
	err := query(ctx, i.IAM, iamVersion, values, &created)
	if call.Is(err, entityThere) {
		var got struct {
			ARN string `xml:"GetRoleResult>Role>Arn"`
		}
		err = query(ctx, i.IAM, iamVersion, url.Values{fieldAction: {"GetRole"}, fieldRole: {name}}, &got)
		created.ARN = got.ARN
	}
	if err != nil {
		return "", err
	}
	err = query(ctx, i.IAM, iamVersion, url.Values{
		fieldAction: {"PutRolePolicy"}, fieldRole: {name},
		"PolicyName": {name}, "PolicyDocument": {policy},
	}, nil)
	return created.ARN, err
}

// Caller gives the ARN the credentials sign in as, proving they work.
func (i IAM) Caller(ctx context.Context) (string, error) {
	var who struct {
		ARN string `xml:"GetCallerIdentityResult>Arn"`
	}
	err := query(ctx, i.STS, stsVersion, url.Values{fieldAction: {"GetCallerIdentity"}}, &who)
	return who.ARN, err
}

// Denied gives the actions the principal is not allowed, from IAM's policy simulation, on the resources named, or on
// every resource (IAM's "*") when none is named.
func (i IAM) Denied(ctx context.Context, principal string, actions []string, resources ...string) ([]string, error) {
	values := url.Values{fieldAction: {"SimulatePrincipalPolicy"}, "PolicySourceArn": {principal}}
	for at, action := range actions {
		values.Set("ActionNames.member."+strconv.Itoa(at+1), action)
	}
	for at, resource := range resources {
		values.Set("ResourceArns.member."+strconv.Itoa(at+1), resource)
	}
	var simulated struct {
		Results []struct {
			Action   string `xml:"EvalActionName"`
			Decision string `xml:"EvalDecision"`
		} `xml:"SimulatePrincipalPolicyResult>EvaluationResults>member"`
	}
	if err := query(ctx, i.IAM, iamVersion, values, &simulated); err != nil {
		return nil, err
	}
	denied := []string{}
	allowed := map[string]bool{}
	for _, result := range simulated.Results {
		allowed[result.Action] = result.Decision == "allowed"
	}
	for _, action := range actions {
		if !allowed[action] {
			denied = append(denied, action)
		}
	}
	return denied, nil
}

// RoleTags reads a role's tags.
func (i IAM) RoleTags(ctx context.Context, name string) (map[string]string, error) {
	var listed struct {
		Tags []struct {
			Key   string `xml:"Key"`
			Value string `xml:"Value"`
		} `xml:"ListRoleTagsResult>Tags>member"`
	}
	if err := query(ctx, i.IAM, iamVersion, url.Values{fieldAction: {"ListRoleTags"}, fieldRole: {name}},
		&listed); err != nil {
		return nil, err
	}
	tags := map[string]string{}
	for _, tag := range listed.Tags {
		tags[tag.Key] = tag.Value
	}
	return tags, nil
}
