package memory_test

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

var errDown = errors.New("the store is down")

type mapDriver struct {
	records  map[wire.Key]wire.Record
	failGet  bool
	failPut  bool
	failScan bool
	failDrop bool
}

func newMapDriver() *mapDriver {
	return &mapDriver{records: map[wire.Key]wire.Record{}}
}

func (d *mapDriver) Declare() wire.Declaration {
	return wire.Declaration{Memory: wire.Version, Driver: "map"}
}

func (d *mapDriver) Get(_ context.Context, key wire.Key) (wire.Record, bool, error) {
	if d.failGet {
		return wire.Record{}, false, errDown
	}
	record, found := d.records[key]
	return record, found, nil
}

func (d *mapDriver) PutIfVersion(_ context.Context, put wire.Put) (wire.PutResult, error) {
	if d.failPut {
		return wire.PutResult{}, errDown
	}
	version := d.records[put.Key].Version + 1
	d.records[put.Key] = wire.Record{Key: put.Key, Version: version, Expires: put.Expires, Body: put.Body}
	return wire.PutResult{Outcome: wire.OutcomeStored, Version: version}, nil
}

func (d *mapDriver) Delete(_ context.Context, key wire.Key) (int, error) {
	if d.failDrop {
		return 0, errDown
	}
	_, found := d.records[key]
	delete(d.records, key)
	if found {
		return 1, nil
	}
	return 0, nil
}

func (d *mapDriver) DeleteSubject(context.Context, wire.Subject) (int, error) {
	return 0, nil
}

func (d *mapDriver) ListSubject(context.Context, wire.Subject) ([]wire.Record, error) {
	return nil, nil
}

func (d *mapDriver) ScanRelock(context.Context, wire.RelockScan) (wire.RelockPage, error) {
	return wire.RelockPage{Done: true}, nil
}

func (d *mapDriver) ScanExpired(_ context.Context, scan wire.Scan) ([]wire.Key, error) {
	if d.failScan {
		return nil, errDown
	}
	var keys []wire.Key
	for key, record := range d.records {
		if key.Tenant == scan.Tenant && record.Expires != nil && record.Expires.Before(scan.Now) {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func (d *mapDriver) Count(context.Context, wire.CountOf) (int, error) {
	return len(d.records), nil
}

func (d *mapDriver) put(key wire.Key, expires *time.Time) {
	d.records[key] = wire.Record{Key: key, Version: 1, Expires: expires}
}
