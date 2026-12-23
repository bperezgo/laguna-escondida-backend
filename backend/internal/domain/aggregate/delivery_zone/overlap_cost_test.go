package delivery_zone

import (
	"math"
	"testing"
	"time"

	zoneError "laguna-escondida/backend/internal/domain/aggregate/delivery_zone/error"
	baseError "laguna-escondida/backend/internal/platform/shared/domain/error"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Generous, for a loaded CI machine under -race.
const maxComparisonTime = 5 * time.Second

// thinTriangles are count wide, flat triangles stacked in latitude, 4 positions each.
func thinTriangles(count int, lat float64) *Aggregate {
	a := &Aggregate{id: "triangles"}
	for i := range count {
		x, y := -74.10+0.00001*float64(i), lat+0.0001*float64(i)
		a.polygons = append(a.polygons, polygon{{{x, y}, {x + 0.05, y}, {x + 0.05, y + 0.00002}, {x, y}}})
	}
	return a
}

// slantedComb is one ring of long flat teeth. Each tooth slants a little more than the one
// before, so two combs cross at thousands of different longitudes.
func slantedComb(teeth int, slope float64) *Aggregate {
	r := ring{{-74.11, 4.58}}
	for i := range teeth {
		y := 4.58 + 0.0001*float64(i)
		rise := slope * (1 + float64(i)/float64(teeth))
		r = append(r, []float64{-74.10, y}, []float64{-74.05, y + rise}, []float64{-74.05, y + rise + 0.00005}, []float64{-74.10, y + 0.00005})
	}
	r = append(r, []float64{-74.11, 4.58 + 0.0001*float64(teeth)}, []float64{-74.11, 4.58})
	return &Aggregate{id: "comb", polygons: []polygon{{r}}}
}

func holedSquare(holes int) *Aggregate {
	p := polygon{{{-74.10, 4.50}, {-74.04, 4.50}, {-74.04, 4.70}, {-74.10, 4.70}, {-74.10, 4.50}}}
	for _, t := range thinTriangles(holes, 4.58).polygons {
		p = append(p, t[0])
	}
	return &Aggregate{id: "holed", polygons: []polygon{p}}
}

func TestOverlapArea_ManyPartsAreCheap(t *testing.T) {
	tests := map[string][2]*Aggregate{
		"disjoint thin parts": {thinTriangles(800, 4.58), thinTriangles(800, 4.58005)},
		"many holes":          {holedSquare(800), holedSquare(800)},
	}
	for name, zones := range tests {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := zones[0].OverlapArea(zones[1])

			require.NoError(t, err)
			elapsed := time.Since(start)
			t.Log(elapsed)
			assert.Less(t, elapsed, maxComparisonTime)
		})
	}
}

func TestOverlapArea_DenseOutlinesAreRefused(t *testing.T) {
	_, err := slantedComb(499, 0).OverlapArea(slantedComb(499, 0.0004))

	var refusal *baseError.BaseError
	require.ErrorAs(t, err, &refusal)
	assert.Equal(t, baseError.ErrorCode(zoneError.CodeInvalidBoundary), refusal.GetCode())
	assert.Contains(t, refusal.Error(), "too complex to compare")
}

// A real zone has a few sides at each longitude, so the limits must not reach it.
func TestOverlapArea_DetailedOutlinesAreCompared(t *testing.T) {
	circle := func(lng float64) *Aggregate {
		var r ring
		for k := range 1999 {
			a := 2 * math.Pi * float64(k) / 1999
			r = append(r, []float64{lng + 0.01*math.Cos(a), 4.60 + 0.01*math.Sin(a)})
		}
		return &Aggregate{polygons: []polygon{{append(r, r[0])}}}
	}

	area, err := circle(-74.30).OverlapArea(circle(-74.295))

	require.NoError(t, err)
	// Two circles of radius r, centers r/2 apart: 2r²·acos(1/4) - (r/4)·√(4r² - r²/4).
	lens := (2*math.Acos(0.25) - 0.25*math.Sqrt(3.75)) * 1e-4
	want := lens * metersPerDegree * metersPerDegree * math.Cos(4.60*math.Pi/180)
	assert.InEpsilon(t, want, area, 1e-4)
}
