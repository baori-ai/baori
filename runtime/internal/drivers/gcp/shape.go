package gcp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const (
	trafficLatest   = "TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST"
	trafficRevision = "TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION"
	ingressAll      = "INGRESS_TRAFFIC_ALL"
	ingressNone     = "INGRESS_TRAFFIC_NONE"
	updateTries     = 3
	keyName         = "name"
	keyLabels       = "labels"
	keyPercent      = "percent"
	keyTemplate     = "template"
	keyType         = "type"
	keyEnv          = "env"
	keyIngress      = "ingress"
	keyTraffic      = "traffic"
	keyScaling      = "scaling"
	keyInvoker      = "invokerIamDisabled"
)

// ErrConflict refuses a change that lost to another writer on every try.
var ErrConflict = errors.New("another change to the Cloud Run service kept winning; run the command again")

type doc = map[string]any

type operation struct {
	Name string `json:"name"`
}

func child(parent doc, key string) doc {
	if existing, found := parent[key].(doc); found {
		return existing
	}
	made := doc{}
	parent[key] = made
	return made
}

func container(service doc) doc {
	template := child(service, keyTemplate)
	list, _ := template["containers"].([]any)
	if len(list) == 0 {
		list = []any{doc{}}
		template["containers"] = list
	}
	first, _ := list[0].(doc)
	return first
}

func text(parent doc, key string) string {
	value, _ := parent[key].(string)
	return value
}

func labelsIn(parent doc) map[string]string { return labelsAt(parent, keyLabels) }

func labelsAt(parent doc, key string) map[string]string {
	out := map[string]string{}
	raw, _ := parent[key].(doc)
	for key, value := range raw {
		out[key], _ = value.(string)
	}
	return out
}

func (d *Driver) readService(ctx context.Context, n names) (doc, error) {
	var service doc
	_, err := d.client(hostRun).Call(ctx, rest.Request{Method: http.MethodGet, Path: "/v2/" + n.service()}, &service)
	return service, err
}

func (d *Driver) patchService(ctx context.Context, n names, service doc) error {
	body := doc{}
	for _, key := range writable() {
		if value, found := service[key]; found {
			body[key] = value
		}
	}
	var started operation
	request := rest.Request{Method: http.MethodPatch, Path: "/v2/" + n.service(), JSON: body}
	if _, err := d.client(hostRun).Call(ctx, request, &started); err != nil {
		return err
	}
	return d.waitRun(ctx, started)
}

func (d *Driver) waitRun(ctx context.Context, started operation) error {
	if started.Name == "" {
		return rest.ErrNoOperation
	}
	return d.client(hostRun).GoogleOperation(ctx, "/v2/"+started.Name, poll("on a Cloud Run service"))
}

func (d *Driver) update(ctx context.Context, n names, change func(doc)) error {
	for range updateTries {
		service, err := d.readService(ctx, n)
		if err != nil {
			return err
		}
		change(service)
		err = d.patchService(ctx, n, service)
		if !rest.IsStatus(err, http.StatusConflict, http.StatusPreconditionFailed) {
			return err
		}
	}
	return ErrConflict
}

type revision struct {
	name    string
	image   string
	created time.Time
}

func (d *Driver) revisions(ctx context.Context, n names) ([]revision, error) {
	found := []revision{}
	first := rest.Request{Method: http.MethodGet, Path: "/v2/" + n.service() + "/revisions"}
	err := d.client(hostRun).Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		var page struct {
			Revisions []struct {
				Name       string `json:"name"`
				CreateTime string `json:"createTime"`
				Containers []struct {
					Image string `json:"image"`
				} `json:"containers"`
			} `json:"revisions"`
			Next string `json:"nextPageToken"`
		}
		if err := answer.Decode(&page); err != nil {
			return nil, err
		}
		for _, one := range page.Revisions {
			made, _ := time.Parse(time.RFC3339Nano, one.CreateTime)
			held := revision{name: last(one.Name), created: made}
			if len(one.Containers) > 0 {
				held.image = one.Containers[0].Image
			}
			found = append(found, held)
		}
		return next(first, page.Next), nil
	})
	slices.SortFunc(found, func(a, b revision) int { return b.created.Compare(a.created) })
	return found, err
}

func next(first rest.Request, token string) *rest.Request {
	if token == "" {
		return nil
	}
	again := first
	again.Query = map[string][]string{"pageToken": {token}}
	return &again
}

func digestOf(image string) string {
	_, digest, found := strings.Cut(image, "@")
	if !found {
		return ""
	}
	return digest
}

func writable() []string {
	return []string{keyLabels, keyIngress, keyInvoker, keyTemplate, keyTraffic, keyScaling, "etag"}
}
