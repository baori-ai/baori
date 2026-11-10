package main

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/anthropic"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
)

const (
	driverAnthropic = "anthropic"
	keySetting      = "key"
	callLimit       = 60 * time.Second
)

// liveModels reads the models file and each model connection's key from the guard's own environment, once, at start.
// The key is held in the adapter's memory only. With no --models-live it gives nothing, and every AI step is answered
// by its fake.
func liveModels(s serving, table *connections.Table) (*engine.Models, error) {
	if !s.options.modelsLive {
		return nil, nil
	}
	file, err := models.Load(s.options.models)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w", err)
	}
	callers := map[string]models.Caller{}
	for _, name := range connectionsOf(file) {
		caller, err := callerOf(s, table, name)
		if err != nil {
			return nil, err
		}
		callers[name] = caller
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
	slices.Sort(names)
	return names
}

func callerOf(s serving, table *connections.Table, name string) (models.Caller, error) {
	if table == nil || !table.Known(name) {
		return nil, fmt.Errorf("guard serve: the models file calls through the connection %s, "+
			"which the connections file does not declare, so run baori build", name)
	}
	if driver := table.Driver(name); driver != driverAnthropic {
		return nil, fmt.Errorf("guard serve: the connection %s has the driver %s, and this guard calls models "+
			"through %s only", name, driver, driverAnthropic)
	}
	key := keyOf(table.Connections[name])
	value := s.env(key)
	if key == "" || value == "" {
		return nil, fmt.Errorf("guard serve: the model connection %s needs %s set in the guard's environment, "+
			"set it in .env and start again", name, orUnnamed(key))
	}
	return anthropic.New(value, &http.Client{Transport: directTransport()}), nil
}

func keyOf(connection connections.Connection) string {
	for _, read := range connection.Env {
		if read.Setting == keySetting {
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

// spendOf opens the month spend record a guard with live models keeps; without them there is nothing to spend.
func spendOf(s serving, live *engine.Models) (store.Spend, error) {
	if live == nil {
		return nil, nil
	}
	now := time.Now()
	if s.clock != nil {
		now = s.clock.Now()
	}
	record, err := spend.Open(s.options.spend, now, s.logger)
	if err != nil {
		return nil, fmt.Errorf("guard serve: %w, so check %s can be written and start again", err, s.options.spend)
	}
	return record, nil
}

// osEnv reads the guard's own environment.
func osEnv(key string) string {
	return os.Getenv(key)
}
