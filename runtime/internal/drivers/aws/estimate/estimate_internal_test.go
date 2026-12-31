package estimate

import (
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// @obligation AC-39
// Covers AC-39
func TestAC39TheEstimateRoundsHalfACentUpAndZeroToZero(t *testing.T) {
	cases := map[float64]float64{1.005: 1.01, 2.675: 2.68, 0.125: 0.13, 0: 0, 1.0049: 1, 3.6033399999999998: 3.6}
	for figure, want := range cases {
		if got := cents(figure); got != want {
			t.Errorf("%v rounds to %v, want %v", figure, got, want)
		}
	}
}

// @obligation AC-40 AC-38
// Covers AC-40
// Covers AC-38
func TestAC40AC38TheEstimateThatPrinted3Point6033IsRoundedAndNamesUSEast1Prices(t *testing.T) {
	estimate := Monthly(drivers.Scaling{Lanes: 1, MemoryMB: 1024})
	if estimate.Monthly != 3.6 || estimate.Basis[0] != "x86 Lambda list prices in us-east-1 on 21 November 2026" {
		t.Fatalf("the estimate is %+v", estimate)
	}
}

func TestAnEstimateSaysThatLanesAreACapAndChangeNoPrice(t *testing.T) {
	one, eight := Monthly(drivers.Scaling{Lanes: 1}), Monthly(drivers.Scaling{Lanes: 8})
	said := "lanes cap how many calls run at once and add no cost"
	if one.Monthly != eight.Monthly || !slices.Contains(eight.Basis, said) {
		t.Fatalf("1 lane costs %v and 8 lanes %v, on the basis %q", one.Monthly, eight.Monthly, eight.Basis)
	}
}

func TestAnEstimateWithNoMemoryNamedIsOfTheDefaultMemory(t *testing.T) {
	want := Monthly(drivers.Scaling{Reserved: 1, MemoryMB: defaultMemoryMB})
	if got := Monthly(drivers.Scaling{Reserved: 1}); got.Monthly != want.Monthly || got.Basis[1] != want.Basis[1] {
		t.Fatalf("the estimate is %+v, want %+v", got, want)
	}
}
