package driver

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The list prices an estimate is worked out from, in US dollars, for x86 Lambda in us-east-1 as published on
// 21 November 2026. They are inputs to an estimate, never a bill.
const (
	pricePerWarmGBSecond   = 0.0000041667
	pricePerGBSecond       = 0.0000166667
	pricePerMillionCalls   = 0.20
	pricePerMillionDesk    = 1.25
	secondsInMonth         = 30 * 24 * 3600
	assumedCallsPerMonth   = 100_000
	assumedSecondsPerCall  = 2
	defaultMemoryMB        = 1024
	megabytesInGigabyte    = 1024
	deskWritesPerCall      = 2
	callsInMillion         = 1_000_000
	estimateCurrency       = "USD"
	basisPricesLine        = "x86 Lambda list prices in us-east-1 on 21 November 2026"
	basisNotIncludedLine   = "Aurora Serverless v2, S3 storage, API Gateway and data transfer are not included"
	basisAssumedCallsLines = " calls a month of "
)

func (d *Driver) now() time.Time {
	if d.cfg.Clock == nil {
		return scheduler.SystemClock{}.Now()
	}
	return d.cfg.Clock.Now()
}

// EstimateCost works out a monthly estimate from the scaling alone, labelled as an estimate, with every assumption
// in its basis. It reads nothing from the account. Every region is priced at the us-east-1 list prices, which the
// first line of the basis names and deploy prints in the estimate line, and the figure is rounded to the cent, so
// the JSON and every consumer get the same rounded value.
func (d *Driver) EstimateCost(
	_ context.Context, _ drivers.EnvironmentRef, scaling drivers.Scaling,
) (drivers.Estimate, error) {
	memory := scaling.MemoryMB
	if memory <= 0 {
		memory = defaultMemoryMB
	}
	gigabytes := float64(memory) / megabytesInGigabyte
	warm := float64(scaling.Reserved) * gigabytes * secondsInMonth * pricePerWarmGBSecond
	calls := float64(assumedCallsPerMonth) * (pricePerMillionCalls/callsInMillion +
		gigabytes*assumedSecondsPerCall*pricePerGBSecond + deskWritesPerCall*pricePerMillionDesk/callsInMillion)
	return drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: estimateCurrency, Monthly: cents(warm + calls),
		Basis: []string{
			basisPricesLine,
			strconv.Itoa(scaling.Reserved) + " warm copies of " + strconv.Itoa(memory) + " MB all month",
			strconv.Itoa(assumedCallsPerMonth) + basisAssumedCallsLines + strconv.Itoa(assumedSecondsPerCall) +
				" seconds each, with two front desk writes per call",
			basisNotIncludedLine,
		},
	}, nil
}

// cents rounds a figure to the cent, half a cent up. It rounds to a millionth first, so a figure such as 1.005, which
// a float holds as 1.00499..., still rounds up.
func cents(figure float64) float64 {
	millionths := math.Round(figure * 1e6)
	return math.Round(millionths/1e4) / 100
}
