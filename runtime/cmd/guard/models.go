package main

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
	"github.com/baori-ai/baori/runtime/internal/models/compatible"
	"github.com/baori-ai/baori/runtime/internal/models/local"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
	"github.com/baori-ai/baori/runtime/internal/secrets"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

const (
	driverAnthropic = "anthropic"
	driverOpenAI    = "openai"
	driverLocal     = "local"
	driverCompat    = "compatible"
	keySetting      = "key"
	urlSetting      = "url"
	callLimit       = 60 * time.Second
)

// drivers are the model drivers this guard calls, each building its adapter from the connection's settings as read
// from the guard's environment.
func driverTable() map[string]func(settings map[string]string, doer *http.Client) (models.Caller, error) {
	return map[string]func(settings map[string]string, doer *http.Client) (models.Caller, error){
		driverAnthropic: func(settings map[string]string, doer *http.Client) (models.Caller, error) {
			return anthropic.New(settings[keySetting], doer), nil
		},
		driverOpenAI: func(settings map[string]string, doer *http.Client) (models.Caller, error) {
			return embedding{openai.New(settings[keySetting], doer), openai.NewEmbedder(settings[keySetting], doer)}, nil
		},
		driverLocal: func(settings map[string]string, doer *http.Client) (models.Caller, error) {
			caller, err := local.New(settings[urlSetting], settings[keySetting], doer)
			if err != nil {
				return nil, err
			}
			embedder, err := local.NewEmbedder(settings[urlSetting], settings[keySetting], doer)
			return embedding{caller, embedder}, err
		},
		driverCompat: func(settings map[string]string, doer *http.Client) (models.Caller, error) {
			caller, err := compatible.New(settings[urlSetting], settings[keySetting], doer)
			if err != nil {
				return nil, err
			}
			embedder, err := compatible.NewEmbedder(settings[urlSetting], settings[keySetting], doer)
			return embedding{caller, embedder}, err
		},
	}
}

// embedding is a model connection that both calls models and embeds texts, through the one key the guard holds.
type embedding struct {
	models.Caller
	models.Embedder
}

// Background gives the background mode of the model caller, and false when its driver has none.
func (e embedding) Background() (models.Background, bool) {
	return models.BackgroundOf(e.Caller)
}

// needs is the setting each driver cannot start without.
func needsOf(driver string) string {
	return map[string]string{
		driverAnthropic: keySetting, driverOpenAI: keySetting, driverLocal: urlSetting, driverCompat: keySetting,
	}[driver]
}

// liveModels reads the models file and each model connection's key through the secrets reader, on each call. The
// key is held in the adapter's memory only. With no --models-live it gives nothing, and every AI step is answered
// by its fake.
func liveModels(s serving, table *connections.Table) (*engine.Models, error) {
	if !s.options.ModelsLive {
		return nil, nil
	}
	file, err := models.Load(s.options.Models)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	callers, background := map[string]models.Caller{}, []string{}
	for _, name := range connectionsOf(file) {
		caller, err := callerOf(s, table, name)
		if err != nil {
			return nil, err
		}
		callers[name] = caller
		if _, has := models.BackgroundOf(caller); has {
			background = append(background, name)
		}
	}
	if err := callback.CheckSecretNames(background); err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	return &engine.Models{Table: file, Callers: callers, Limit: callLimit}, nil
}

func connectionsOf(file *models.Table) []string {
	names := []string{}
	for _, entries := range file.Models {
		for _, entry := range entries {
			if !slices.Contains(names, entry.Connection) {
				names = append(names, entry.Connection)
			}
		}
	}
	for _, embedding := range file.Embeddings {
		if !slices.Contains(names, embedding.Connection) {
			names = append(names, embedding.Connection)
		}
	}
	slices.Sort(names)
	return names
}

func callerOf(s serving, table *connections.Table, name string) (models.Caller, error) {
	return fencedCallerOf(s, table, name, connections.Fence{})
}

func fencedCallerOf(s serving, table *connections.Table, name string, fence connections.Fence) (models.Caller, error) {
	if table == nil || !table.Known(name) {
		return nil, fmt.Errorf("guard serve: the models file calls through the connection %s, "+
			"which the connections file does not declare, so run baori build", name)
	}
	driver := table.Driver(name)
	build, ok := driverTable()[driver]
	if !ok {
		return nil, fmt.Errorf("guard serve: the connection %s has the driver %s, and this guard calls models "+
			"through %s, %s, %s and %s only", name, driver, driverAnthropic, driverCompat, driverOpenAI, driverLocal)
	}
	settings := map[string]string{}
	if address, ok := table.Connections[name].Settings[urlSetting].(string); ok {
		settings[urlSetting] = address
	}
	for _, read := range table.Connections[name].Env {
		settings[read.Setting] = s.env(read.Key)
	}
	if needed := needsOf(driver); settings[needed] == "" {
		return nil, fmt.Errorf("guard serve: the model connection %s needs %s set in the guard's environment, "+
			"set it in .env and start again", name, orUnnamed(keyOf(table.Connections[name], needed)))
	}
	transport, err := modelTransport(table, name, settings[urlSetting], fence)
	if err != nil {
		return nil, err
	}
	return rekeyedOf(s, keyOf(table.Connections[name], keySetting), settings, func(keyed map[string]string) (
		models.Caller, error,
	) {
		return build(keyed, &http.Client{Transport: transport})
	}, name)
}

// rekeyedOf builds a model connection whose key is read through the secrets reader on each call.
func rekeyedOf(s serving, key string, settings map[string]string,
	build func(map[string]string) (models.Caller, error), name string,
) (models.Caller, error) {
	rebuilt, err := secrets.NewRebuilt(keyReader(s, key), func(value string) (models.Caller, error) {
		keyed := maps.Clone(settings)
		if key != "" {
			keyed[keySetting] = value
		}
		return build(keyed)
	})
	if err != nil {
		return nil, fmt.Errorf("guard serve: the model connection %s: %w, so fix its url in .env", name, err)
	}
	if current, _ := rebuilt.Current(); isEmbedder(current) {
		return rekeyedEmbedding{rekeyed{rebuilt}}, nil
	}
	return rekeyed{rebuilt}, nil
}

// rekeyed is a model connection whose key is read through the secrets reader on each call, so a rotated key is used
// within the cache time with no restart; its client is built again only once the key changed.
type rekeyed struct {
	held *secrets.Rebuilt[models.Caller]
}

// Call refuses a call once the key can no longer be read, past the one extra cache period.
func (r rekeyed) Call(ctx context.Context, req models.Request) models.Answer {
	client, err := r.held.Current()
	if err != nil {
		return models.Answer{Outcome: models.OutcomeRefused, Reason: gone(err)}
	}
	return client.Call(ctx, req)
}

// Background gives the background mode of the connection's client now, and false when its driver has none or its
// key can no longer be read.
func (r rekeyed) Background() (models.Background, bool) {
	client, err := r.held.Current()
	if err != nil {
		return nil, false
	}
	return models.BackgroundOf(client)
}

// rekeyedEmbedding is a rekeyed connection that also embeds texts.
type rekeyedEmbedding struct {
	rekeyed
}

func (r rekeyedEmbedding) Embed(ctx context.Context, req models.EmbedRequest) models.Embedded {
	client, err := r.held.Current()
	if err != nil {
		return models.Embedded{Outcome: models.OutcomeRefused, Reason: gone(err)}
	}
	return client.(models.Embedder).Embed(ctx, req)
}

func isEmbedder(client models.Caller) bool {
	_, embeds := client.(models.Embedder)
	return embeds
}

// keyReader reads a connection's key through the secrets reader, so a key whose source was removed is refused once
// the one extra cache period passed; a connection with no key reads none.
func keyReader(s serving, key string) func() (string, error) {
	return func() (string, error) {
		if key == "" || s.secrets == nil {
			return s.env(key), nil
		}
		return s.secrets.Get(key)
	}
}

// gone is what a call refused for a key that can no longer be read says: the name and the fix, never a value.
func gone(err error) string {
	return "its model key can no longer be read, so new calls are refused; put the key back in its source: " +
		err.Error()
}

func keyOf(connection connections.Connection, setting string) string {
	for _, read := range connection.Env {
		if read.Setting == setting {
			return read.Key
		}
	}
	return ""
}

func orUnnamed(key string) string {
	if key == "" {
		return "a key read through env()"
	}
	return key
}

// modelTransport is the network a model connection calls through: for the generic driver the connection's fenced
// network to the one server its base address names, refused at start when that host is not one the connection
// declares; for the others the direct transport to the host their adapter fixes.
func modelTransport(table *connections.Table, name, address string, fence connections.Fence) (
	http.RoundTripper, error,
) {
	if table.Driver(name) != driverCompat {
		return directTransport(), nil
	}
	base, err := compatible.Base(address)
	if err != nil {
		return nil, fmt.Errorf("guard serve: the model connection %s: %w, so fix its url in config/connections.ts",
			name, err)
	}
	if err := table.ReachHTTP(name, base.Hostname()); err != nil {
		return nil, fmt.Errorf("guard serve: the model connection %s: %w", name, err)
	}
	return table.Exact(name, fence, 0, connections.ServerOf(base, false)), nil
}

// directTransport reaches the host the adapter fixes and nothing else: no proxy is read from the environment.
func directTransport() *http.Transport {
	transport, _ := http.DefaultTransport.(*http.Transport)
	direct := transport.Clone()
	direct.Proxy = nil
	return direct
}

// liveParts gives the live models and the month spend record they keep, both nil on fakes.
func liveParts(s serving, table *connections.Table) (*engine.Models, store.Spend, error) {
	live, err := liveModels(s, table)
	if err != nil {
		return nil, nil, err
	}
	record, err := spendOf(s, live)
	return live, record, err
}

// spendOf opens the month spend a guard with live models keeps: the tables of its durable store, or the spend file on
// --store memory; without live models there is nothing to spend.
func spendOf(s serving, live *engine.Models) (store.Spend, error) {
	if live == nil {
		return nil, nil
	}
	now := time.Now()
	if s.clock != nil {
		now = s.clock.Now()
	}
	if s.kept != nil && s.kept.months != nil {
		months, err := s.kept.months.MonthSpend(context.Background(), now)
		if err != nil {
			return nil, fmt.Errorf("guard serve: %w, so check the store %s can be written and start again", err,
				s.kept.name)
		}
		return months, nil
	}
	record, err := spend.Open(s.options.Spend, now, s.logger)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w, so check %s can be written and start again", err, s.options.Spend)
	}
	return record, nil
}

// osEnv reads the guard's own environment.
func osEnv(key string) string {
	return os.Getenv(key)
}
