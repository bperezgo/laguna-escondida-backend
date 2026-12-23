package delivery_zone

import (
	"cmp"
	"math"
	"reflect"
	"slices"

	zoneError "laguna-escondida/backend/internal/domain/aggregate/delivery_zone/error"
)

const (
	// Borders reused from a neighbor measure 0; this absorbs coordinates rounded elsewhere.
	maxOverlapArea        = 100.0
	maxOverlapBreakpoints = 20000
	metersPerDegree       = 111320.0
)

type side struct{ p, q []float64 }

// interval is a [low, high] stretch of a vertical line.
type interval [2]float64

// OverlapArea is the area in m² shared by both zones, whether or not they are active.
// It sums vertical slabs cut at every pin and crossing, so the shared height is linear in each.
func (a *Aggregate) OverlapArea(other *Aggregate) (float64, error) {
	minX, maxX, minY, maxY := a.bounds()
	otherMinX, otherMaxX, otherMinY, otherMaxY := other.bounds()
	x0, x1 := max(minX, otherMinX), min(maxX, otherMaxX)
	y0, y1 := max(minY, otherMinY), min(maxY, otherMaxY)
	if x0 >= x1 || y0 >= y1 {
		return 0, nil
	}

	xs, err := breakpoints(append(a.sides(), other.sides()...), x0, x1)
	if err != nil {
		return 0, err
	}

	area := 0.0
	for i := 1; i < len(xs); i++ {
		l, r := xs[i-1], xs[i]
		m := (l + r) / 2
		height := 0.0
		for _, shared := range intersect(a.intervalsAt(m), other.intervalsAt(m)) {
			height += shared[1] - shared[0]
		}
		area += (r - l) * height
	}
	return area * metersPerDegree * metersPerDegree * math.Cos((y0+y1)/2*math.Pi/180), nil
}

// CheckOverlap reports the first of others that shares more than the tolerated area.
func (a *Aggregate) CheckOverlap(others []*Aggregate) error {
	for _, other := range others {
		if other.id == a.id {
			continue
		}
		area, err := a.OverlapArea(other)
		if err != nil {
			return err
		}
		if area > maxOverlapArea {
			return zoneError.NewOverlapError(other.name, area)
		}
	}
	return nil
}

func (a *Aggregate) SameBoundary(other *Aggregate) bool {
	return reflect.DeepEqual(a.polygons, other.polygons)
}

func (a *Aggregate) bounds() (minX, maxX, minY, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, p := range a.polygons {
		for _, position := range p[0] {
			minX, maxX = min(minX, position[0]), max(maxX, position[0])
			minY, maxY = min(minY, position[1]), max(maxY, position[1])
		}
	}
	return minX, maxX, minY, maxY
}

func (a *Aggregate) sides() []side {
	var sides []side
	for _, p := range a.polygons {
		for _, r := range p {
			for i := 1; i < len(r); i++ {
				sides = append(sides, side{r[i-1], r[i]})
			}
		}
	}
	return sides
}

func (a *Aggregate) intervalsAt(x float64) []interval {
	var zone []interval
	for _, p := range a.polygons {
		filled := p[0].intervalsAt(x)
		for _, hole := range p[1:] {
			filled = subtract(filled, hole.intervalsAt(x))
		}
		zone = union(zone, filled)
	}
	return zone
}

func (r ring) intervalsAt(x float64) []interval {
	var ys []float64
	for i := 1; i < len(r); i++ {
		p, q := r[i-1], r[i]
		if (p[0] > x) != (q[0] > x) {
			ys = append(ys, p[1]+(q[1]-p[1])*(x-p[0])/(q[0]-p[0]))
		}
	}
	slices.Sort(ys)
	intervals := make([]interval, 0, len(ys)/2)
	for i := 1; i < len(ys); i += 2 {
		intervals = append(intervals, interval{ys[i-1], ys[i]})
	}
	return intervals
}

// breakpoints are the x of every pin and crossing between x0 and x1, sorted.
func breakpoints(sides []side, x0, x1 float64) ([]float64, error) {
	xs := []float64{x0, x1}
	add := func(x float64) {
		if x > x0 && x < x1 {
			xs = append(xs, x)
		}
	}
	for i, s := range sides {
		add(s.p[0])
		for _, t := range sides[i+1:] {
			if x, ok := crossingX(s, t); ok {
				add(x)
			}
		}
		if len(xs) > maxOverlapBreakpoints {
			return nil, zoneError.NewInvalidBoundaryError("the outline is too complex to compare with the other zones")
		}
	}
	slices.Sort(xs)
	return slices.Compact(xs), nil
}

func crossingX(a, b side) (float64, bool) {
	ax, ay := a.q[0]-a.p[0], a.q[1]-a.p[1]
	bx, by := b.q[0]-b.p[0], b.q[1]-b.p[1]
	d := ax*by - ay*bx
	if d == 0 {
		return 0, false
	}
	cx, cy := b.p[0]-a.p[0], b.p[1]-a.p[1]
	t, u := (cx*by-cy*bx)/d, (cx*ay-cy*ax)/d
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return 0, false
	}
	return a.p[0] + t*ax, true
}

func union(a, b []interval) []interval {
	all := slices.Concat(a, b)
	slices.SortFunc(all, func(x, y interval) int { return cmp.Compare(x[0], y[0]) })
	merged := all[:0]
	for _, next := range all {
		if n := len(merged); n > 0 && next[0] <= merged[n-1][1] {
			merged[n-1][1] = max(merged[n-1][1], next[1])
			continue
		}
		merged = append(merged, next)
	}
	return merged
}

// subtract and intersect expect sorted, disjoint intervals.
func subtract(from, holes []interval) []interval {
	var left []interval
	for _, f := range from {
		low := f[0]
		for _, h := range holes {
			if h[1] <= low || h[0] >= f[1] {
				continue
			}
			if h[0] > low {
				left = append(left, interval{low, h[0]})
			}
			low = h[1]
		}
		if low < f[1] {
			left = append(left, interval{low, f[1]})
		}
	}
	return left
}

func intersect(a, b []interval) []interval {
	var shared []interval
	for _, x := range a {
		for _, y := range b {
			if low, high := max(x[0], y[0]), min(x[1], y[1]); low < high {
				shared = append(shared, interval{low, high})
			}
		}
	}
	return shared
}
