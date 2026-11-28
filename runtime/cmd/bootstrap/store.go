package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
)

// keyWakesGroup is the setting the AWS driver gives the function naming its EventBridge Scheduler group; its presence
// says this image's wakes come from outside, so serve arms them there and guard wake handles them.
const keyWakesGroup = "BAORI_WAKES_GROUP"

// keyTarget is the setting a cloud driver gives the image naming its cloud.
const keyTarget = "BAORI_TARGET"

// noStoreLine is the one log line of a Lambda image that has no declared durable store: deploy refuses such an image,
// so the line names how one got here and the fix.
const noStoreLine = "bootstrap: this Lambda image has no declared durable store, so the guard runs on --store memory " +
	"and no scheduled wake can reach its work; declare the Data API store in config/store.ts, run baori build and " +
	"deploy again\n"

// declared says whether the image carries the compiled store choice (config/store.ts), the declared Postgres or Data
// API store serve and guard wake share.
func (img image) declared() bool {
	if img.storeConfig == "" {
		return false
	}
	info, err := os.Stat(filepath.Clean(img.storeConfig))
	return err == nil && info.Mode().IsRegular()
}

// storeArgs are the store flags serve and guard wake both take, so the two can never open different stores. With a
// declared store, or on a cloud whose driver names the run database, they name the compiled store choice and
// connections, which say where the connection's secret lives (never the connection itself), keep any local file under
// the writable data folder, and arm wakes in EventBridge Scheduler when the driver named its group. With none they keep
// the memory store and arm nothing outside.
func storeArgs(getenv func(string) string, img image) []string {
	if !img.declared() && !heldCloud(getenv) {
		return []string{"--store", storeMemory}
	}
	args := []string{
		"--store", filepath.Join(img.data, "baori.db"), "--store-config", img.storeConfig,
		"--connections", img.connections,
	}
	if getenv(keyWakesGroup) != "" {
		args = append(args, "--wakes", wakesEventBridge)
	}
	return args
}

// heldCloud says whether the image runs on Azure, Google Cloud or DigitalOcean, where the guard opens the run database
// the driver's settings name even when the image declared no store, so serve and guard wake still get the durable
// store's flags.
func heldCloud(getenv func(string) string) bool {
	return slices.Contains([]string{"azure", "gcp", "digitalocean"}, getenv(keyTarget))
}

// warnNoStore logs the one line of a Lambda image with no declared durable store.
func warnNoStore(log io.Writer, img image, under bool) {
	if under && !img.declared() {
		_, _ = io.WriteString(log, noStoreLine)
	}
}

// The store and wakes values the guard's flags take.
const (
	storeMemory      = "memory"
	wakesEventBridge = "eventbridge"
)
