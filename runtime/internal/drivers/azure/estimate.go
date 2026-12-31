package azure

import (
	"context"
	"math"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// The list prices an estimate is worked out from, in US dollars, for West Europe, taken from the Azure Retail Prices
// API (https://prices.azure.com/api/retail/prices) and the Azure Container Registry pricing meter on 28 November
// 2026. They are inputs to an estimate, never a bill.
const (
	priceActiveVCPUSecond  = 0.000034
	priceIdleVCPUSecond    = 0.000004
	priceGiBSecond         = 0.000004
	priceMillionRequests   = 0.56
	priceServerHour        = 0.0199
	priceStorageGBMonth    = 0.1369
	priceRegistryDay       = 0.1666
	freeVCPUSeconds        = 180_000
	freeGiBSeconds         = 360_000
	freeRequests           = 2_000_000
	hoursInMonth           = 730
	daysInMonth            = 30.4167
	secondsInMonth         = hoursInMonth * 3600
	assumedRequestsMonth   = 100_000
	assumedSecondsRequest  = 2
	dueRunsMonth           = 43_800
	assumedSecondsDueRun   = 5
	defaultMemoryMB        = 1024
	megabytesInGigabyte    = 1024
	estimateCurrency       = "USD"
	vcpuPerGiB             = 0.5
	basisPricesLine        = "West Europe list prices from the Azure Retail Prices API on 28 November 2026"
	basisNotIncludedLine   = "data transfer, Log Analytics and any extra database storage are not included"
	basisFreeGrantLine     = "the monthly free grant of 180000 vCPU-seconds, 360000 GiB-seconds and 2 million requests"
	basisStandingLineStart = "standing cost: "
	basisLanesLine         = "lanes cap how many copies run at once and add no cost"
)

// StandingMonthly is what the customer pays every month while the environment exists, with nothing running: the
// smallest Burstable database server with 32 GB of storage and the Basic registry. The app and the jobs bill only
// while they run.
func StandingMonthly() float64 {
	return cents(priceServerHour*hoursInMonth + priceStorageGBMonth*serverStorage + priceRegistryDay*daysInMonth)
}

// EstimateCost works out a monthly estimate from the scaling alone, labelled as an estimate, with every assumption in
// its basis. It reads nothing from the account and calls no price API: the prices are a dated table in the code. The
// figure is rounded to the cent.
func (d *Driver) EstimateCost(
	_ context.Context, _ drivers.EnvironmentRef, scaling drivers.Scaling,
) (drivers.Estimate, error) {
	memory := scaling.MemoryMB
	if memory <= 0 {
		memory = defaultMemoryMB
	}
	gib := float64(memory) / megabytesInGigabyte
	vcpu := gib * vcpuPerGiB
	warm := float64(scaling.Reserved) * secondsInMonth
	busy := float64(assumedRequestsMonth * assumedSecondsRequest)
	due := float64(dueRunsMonth * assumedSecondsDueRun)
	vcpuSeconds := busy*vcpu + due*jobCPU
	gibSeconds := (busy+warm)*gib + due*0.5
	compute := math.Max(0, vcpuSeconds-freeVCPUSeconds)*priceActiveVCPUSecond +
		warm*vcpu*priceIdleVCPUSecond + math.Max(0, gibSeconds-freeGiBSeconds)*priceGiBSecond +
		math.Max(0, assumedRequestsMonth-freeRequests)/1e6*priceMillionRequests
	return drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: estimateCurrency, Monthly: cents(StandingMonthly() + compute),
		Basis: []string{
			basisPricesLine,
			basisStandingLineStart + "a Burstable B1ms database server, " + strconv.Itoa(serverStorage) +
				" GB of storage and a Basic registry",
			strconv.Itoa(scaling.Reserved) + " warm replicas of " + strconv.Itoa(memory) + " MB all month",
			basisLanesLine,
			strconv.Itoa(assumedRequestsMonth) + " requests a month of " + strconv.Itoa(assumedSecondsRequest) +
				" seconds each, and the due job every minute",
			basisFreeGrantLine, basisNotIncludedLine,
		},
	}, nil
}

func cents(figure float64) float64 {
	millionths := math.Round(figure * 1e6)
	return math.Round(millionths/1e4) / 100
}
