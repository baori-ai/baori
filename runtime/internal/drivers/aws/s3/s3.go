// Package s3 is an environment's object store in Amazon S3: the bucket, its tags and the lifecycle rules the customer
// chose, each written so a retried call makes one bucket. Nothing here deletes a bucket or an object: removing an
// environment keeps its data.
package s3

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // S3 asks for Content-MD5 as an integrity header, not for security
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Service is the signing name and host of S3.
const Service = "s3"

const (
	namespace    = "http://s3.amazonaws.com/doc/2006-03-01/"
	ownedByYou   = "BucketAlreadyOwnedByYou"
	homeRegion   = "us-east-1"
	headerMD5    = "Content-MD5"
	contentXML   = "application/xml"
	statusOn     = "Enabled"
	defaultAbort = 7
	defaultIA    = 30
)

// Rule is one lifecycle rule: objects under Prefix move to StorageClass after TransitionDays and expire after
// ExpireDays, and an unfinished upload is dropped after AbortDays. A zero number leaves that action out.
type Rule struct {
	ID             string
	Prefix         string
	TransitionDays int
	StorageClass   string
	ExpireDays     int
	AbortDays      int
}

// DefaultRules is the lifecycle an environment gets when the customer chose none: unfinished uploads are dropped
// after 7 days and run folders move to infrequent access after 30, and no object ever expires.
func DefaultRules() []Rule {
	return []Rule{
		{ID: "baori-unfinished-uploads", AbortDays: defaultAbort},
		{ID: "baori-run-folders", Prefix: "runs/", TransitionDays: defaultIA, StorageClass: "STANDARD_IA"},
	}
}

// Client is the S3 API.
type Client struct {
	Call *call.Client
}

func (c Client) put(ctx context.Context, bucket string, query url.Values, body []byte) error {
	header := http.Header{}
	if len(body) > 0 {
		sum := md5.Sum(body) //nolint:gosec // an integrity header S3 asks for
		header.Set(headerMD5, base64.StdEncoding.EncodeToString(sum[:]))
		header.Set("Content-Type", contentXML)
	}
	_, err := c.Call.Do(ctx, call.Request{
		Method: http.MethodPut, Path: "/" + bucket, Query: query, Header: header,
		Body: body,
	})
	return err
}

func xmlOf(value any) []byte {
	var out bytes.Buffer
	_ = xml.NewEncoder(&out).Encode(value)
	return out.Bytes()
}

type location struct {
	XMLName  xml.Name `xml:"CreateBucketConfiguration"`
	NS       string   `xml:"xmlns,attr"`
	Location string   `xml:"LocationConstraint"`
}

// CreateBucket creates the bucket in the client's region, counting one this account already owns as created, then
// writes its tags and lifecycle rules.
func (c Client) CreateBucket(ctx context.Context, bucket string, tags map[string]string, rules []Rule) error {
	var body []byte
	if region := c.Call.Settings.Region; region != homeRegion {
		body = xmlOf(location{NS: namespace, Location: region})
	}
	if err := c.put(ctx, bucket, nil, body); err != nil && !call.Is(err, ownedByYou) {
		return err
	}
	if err := c.put(ctx, bucket, url.Values{"tagging": {""}}, xmlOf(tagging(tags))); err != nil {
		return err
	}
	return c.PutLifecycle(ctx, bucket, rules)
}

type tagSet struct {
	XMLName xml.Name `xml:"Tagging"`
	NS      string   `xml:"xmlns,attr"`
	Tags    []tagXML `xml:"TagSet>Tag"`
}

type tagXML struct {
	Key   string `xml:"Key"`
	Value string `xml:"Value"`
}

func tagging(tags map[string]string) tagSet {
	set := tagSet{NS: namespace}
	for key, value := range tags {
		set.Tags = append(set.Tags, tagXML{Key: key, Value: value})
	}
	return set
}

// PutLifecycle writes the bucket's lifecycle rules, replacing the ones it had.
func (c Client) PutLifecycle(ctx context.Context, bucket string, rules []Rule) error {
	if len(rules) == 0 {
		return fmt.Errorf("the bucket %s needs at least one lifecycle rule", bucket)
	}
	return c.put(ctx, bucket, url.Values{"lifecycle": {""}}, xmlOf(lifecycleOf(rules)))
}

// Lifecycle reads the bucket's lifecycle rules.
func (c Client) Lifecycle(ctx context.Context, bucket string) ([]Rule, error) {
	answer, err := c.Call.Do(ctx, call.Request{
		Method: http.MethodGet, Path: "/" + bucket,
		Query: url.Values{"lifecycle": {""}},
	})
	if err != nil {
		return nil, err
	}
	var read lifecycle
	if err := xml.Unmarshal(answer.Body, &read); err != nil {
		return nil, fmt.Errorf("the lifecycle of %s is not the XML expected: %w", bucket, err)
	}
	return rulesOf(read), nil
}

// Exists says whether the bucket is there and this account reaches it.
func (c Client) Exists(ctx context.Context, bucket string) (bool, error) {
	_, err := c.Call.Do(ctx, call.Request{Method: http.MethodHead, Path: "/" + bucket})
	if call.IsStatus(err, http.StatusNotFound) {
		return false, nil
	}
	return err == nil, err
}
