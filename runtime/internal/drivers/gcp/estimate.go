package gcp

import (
	"context"
	"math"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// The list prices an estimate is worked out from, in US dollars, for us-central1 as read from Google's pricing pages
// on 28 November 2026 (see docs/drivers/gcp.md for each address). They are inputs to an estimate, never a bill, and
// no Cloud Billing API key is used: the table is part of the source and is dated.
const (
	priceRunCPU        = 0.000024
	priceRunMemory     = 0.0000025
	priceRunIdleCPU    = 0.0000025
	priceRunIdleMemory = 0.0000025
	priceRunMillion    = 0.40
	priceJobCPU        = 0.000018
	priceJobMemory     = 0.000002
	priceSQLHour       = 0.0105
	priceSSDGiBHour    = 0.000232877
	priceSchedulerJob  = 0.10
	priceRegistryGiBHr = 0.0001369863
	hoursInMonth       = 730
	secondsInMonth     = 30 * 24 * 3600
	sqlDiskGiB         = 10
	registryGiB        = 2.0
	registryFreeGiB    = 0.5
	assumedRequests    = 100_000
	assumedSeconds     = 2
	tickRuns           = 60 * hoursInMonth
	tickSeconds        = 3
	tickGiB            = 0.5
	defaultMemoryMB    = 1024
	mebibytesInGiB     = 1024
	requestsInMillion  = 1_000_000
	currency           = "USD"
	pricesDate         = "28 November 2026"
)

func cents(figure float64) float64 {
	millionths := math.Round(figure * 1e6)
	return math.Round(millionths/1e4) / 100
}

// EstimateCost works out a monthly estimate from the scaling alone, labelled as an estimate, with every assumption in
// its basis. It reads nothing from the account and uses no billing API.
func (d *Driver) EstimateCost(
	_ context.Context, _ drivers.EnvironmentRef, scaling drivers.Scaling,
) (drivers.Estimate, error) {
	memory := scaling.MemoryMB
	if memory <= 0 {
		memory = defaultMemoryMB
	}
	gib := float64(memory) / mebibytesInGiB
	warm := float64(scaling.Reserved) * secondsInMonth * (priceRunIdleCPU + gib*priceRunIdleMemory)
	calls := assumedRequests * (assumedSeconds*(priceRunCPU+gib*priceRunMemory) + priceRunMillion/requestsInMillion)
	ticks := tickRuns * tickSeconds * (priceJobCPU + tickGiB*priceJobMemory)
	database := hoursInMonth * (priceSQLHour + sqlDiskGiB*priceSSDGiBHour)
	registry := (registryGiB - registryFreeGiB) * priceRegistryGiBHr * hoursInMonth
	return drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: currency,
		Monthly: cents(warm + calls + ticks + database + registry + priceSchedulerJob),
		Basis: []string{
			"Google Cloud list prices for us-central1 read on " + pricesDate + ", before any free tier",
			strconv.Itoa(scaling.Reserved) + " warm Cloud Run copies of 1 vCPU and " + strconv.Itoa(memory) + " MB all month",
			"lanes cap how many copies run at once and add no cost",
			strconv.Itoa(assumedRequests) + " requests a month of " + strconv.Itoa(assumedSeconds) + " seconds each",
			"Cloud SQL db-f1-micro with " + strconv.Itoa(sqlDiskGiB) + " GiB of SSD running all month",
			"the minute tick: " + strconv.Itoa(tickRuns) + " Cloud Run job runs of " + strconv.Itoa(tickSeconds) + " seconds",
			"one Cloud Scheduler job and 2 GiB of Artifact Registry images",
			"network egress, logging and Cloud Monitoring are not included",
		},
	}, nil
}
