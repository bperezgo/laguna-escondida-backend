import type {
  DeliveryZone,
  Position,
  ZoneBoundary,
} from "@/types/deliveryZone";
import { boundaryChanged, polygonsOf } from "./geojson.ts";

// The API (backend delivery_zone/overlap.go) runs the same algorithm and limits.
export const MAX_OVERLAP_AREA_M2 = 100;
const MAX_OVERLAP_BREAKPOINTS = 20000;
const METERS_PER_DEGREE = 111320;

export interface ZoneOverlap {
  zoneId: string;
  zoneName: string;
  areaM2: number;
  shape: Position[][];
}

/** A side of a ring, ordered by longitude so a shared side evaluates identically. */
type Side = [Position, Position];
type Bound = { y: number; side: Side };
type Interval = [Bound, Bound];

interface Box {
  x0: number;
  x1: number;
  y0: number;
  y1: number;
}

function boxOf(boundary: ZoneBoundary): Box {
  const box = { x0: Infinity, x1: -Infinity, y0: Infinity, y1: -Infinity };
  for (const [outer] of polygonsOf(boundary)) {
    for (const [x, y] of outer) {
      box.x0 = Math.min(box.x0, x);
      box.x1 = Math.max(box.x1, x);
      box.y0 = Math.min(box.y0, y);
      box.y1 = Math.max(box.y1, y);
    }
  }
  return box;
}

function ringSides(ring: Position[]): Side[] {
  return ring.slice(1).map((q, i): Side => {
    const p = ring[i];
    return p[0] <= q[0] ? [p, q] : [q, p];
  });
}

function yAt([p, q]: Side, x: number): number {
  return p[1] + ((x - p[0]) * (q[1] - p[1])) / (q[0] - p[0]);
}

function crossingX([p, q]: Side, [r, s]: Side): number | null {
  const d = (q[0] - p[0]) * (s[1] - r[1]) - (q[1] - p[1]) * (s[0] - r[0]);
  if (d === 0) return null;
  const t = ((r[0] - p[0]) * (s[1] - r[1]) - (r[1] - p[1]) * (s[0] - r[0])) / d;
  const u = ((r[0] - p[0]) * (q[1] - p[1]) - (r[1] - p[1]) * (q[0] - p[0])) / d;
  if (t < 0 || t > 1 || u < 0 || u > 1) return null;
  return p[0] + t * (q[0] - p[0]);
}

/** Null when there are too many to compare. */
function breakpoints(
  rings: Position[][],
  sides: Side[],
  { x0, x1 }: Box,
): number[] | null {
  const xs = [x0, x1];
  const add = (x: number) => {
    if (x > x0 && x < x1) xs.push(x);
  };
  for (const ring of rings) for (const [x] of ring) add(x);
  for (let i = 0; i < sides.length; i++) {
    for (let j = i + 1; j < sides.length; j++) {
      const x = crossingX(sides[i], sides[j]);
      if (x !== null) add(x);
    }
    if (xs.length > MAX_OVERLAP_BREAKPOINTS) return null;
  }
  if (xs.length > MAX_OVERLAP_BREAKPOINTS) return null;
  xs.sort((a, b) => a - b);
  return xs.filter((x, i) => i === 0 || x !== xs[i - 1]);
}

function ringIntervals(sides: Side[], x: number): Interval[] {
  const bounds: Bound[] = [];
  for (const side of sides) {
    if (side[0][0] > x !== side[1][0] > x) {
      bounds.push({ y: yAt(side, x), side });
    }
  }
  bounds.sort((a, b) => a.y - b.y);
  const intervals: Interval[] = [];
  for (let i = 0; i + 1 < bounds.length; i += 2) {
    intervals.push([bounds[i], bounds[i + 1]]);
  }
  return intervals;
}

function subtract(intervals: Interval[], holes: Interval[]): Interval[] {
  let rest = intervals;
  for (const [from, to] of holes) {
    const next: Interval[] = [];
    for (const [lo, hi] of rest) {
      if (to.y <= lo.y || from.y >= hi.y) {
        next.push([lo, hi]);
        continue;
      }
      if (from.y > lo.y) next.push([lo, from]);
      if (to.y < hi.y) next.push([to, hi]);
    }
    rest = next;
  }
  return rest;
}

function union(intervals: Interval[]): Interval[] {
  const merged: Interval[] = [];
  for (const [lo, hi] of [...intervals].sort((a, b) => a[0].y - b[0].y)) {
    const last = merged[merged.length - 1];
    if (!last || lo.y > last[1].y) merged.push([lo, hi]);
    else if (hi.y > last[1].y) last[1] = hi;
  }
  return merged;
}

function intersect(a: Interval[], b: Interval[]): Interval[] {
  const shared: Interval[] = [];
  for (const [aLo, aHi] of a) {
    for (const [bLo, bHi] of b) {
      const lo = aLo.y > bLo.y ? aLo : bLo;
      const hi = aHi.y < bHi.y ? aHi : bHi;
      if (hi.y > lo.y) shared.push([lo, hi]);
    }
  }
  return shared;
}

function zoneIntervals(polygons: Side[][][], x: number): Interval[] {
  return union(
    polygons.flatMap(([outer, ...holes]) =>
      subtract(
        ringIntervals(outer, x),
        holes.flatMap((hole) => ringIntervals(hole, x)),
      ),
    ),
  );
}

/** Shared area of two boundaries, or null when they are too complex to compare. */
export function overlapOf(
  a: ZoneBoundary,
  b: ZoneBoundary,
): { areaM2: number; shape: Position[][] } | null {
  const boxA = boxOf(a);
  const boxB = boxOf(b);
  const box = {
    x0: Math.max(boxA.x0, boxB.x0),
    x1: Math.min(boxA.x1, boxB.x1),
    y0: Math.max(boxA.y0, boxB.y0),
    y1: Math.min(boxA.y1, boxB.y1),
  };
  if (box.x0 >= box.x1 || box.y0 >= box.y1) return { areaM2: 0, shape: [] };

  const sidesA = polygonsOf(a).map((polygon) => polygon.map(ringSides));
  const sidesB = polygonsOf(b).map((polygon) => polygon.map(ringSides));
  const rings = [...polygonsOf(a).flat(), ...polygonsOf(b).flat()];
  const xs = breakpoints(rings, [...sidesA, ...sidesB].flat(2), box);
  if (!xs) return null;

  let area = 0;
  const shape: Position[][] = [];
  for (let i = 0; i + 1 < xs.length; i++) {
    const l = xs[i];
    const r = xs[i + 1];
    const m = (l + r) / 2;
    const shared = intersect(
      zoneIntervals(sidesA, m),
      zoneIntervals(sidesB, m),
    );
    for (const [lo, hi] of shared) {
      area += (r - l) * (hi.y - lo.y);
      const start: Position = [l, yAt(lo.side, l)];
      shape.push([
        start,
        [r, yAt(lo.side, r)],
        [r, yAt(hi.side, r)],
        [l, yAt(hi.side, l)],
        [start[0], start[1]],
      ]);
    }
  }
  const latitude = (((box.y0 + box.y1) / 2) * Math.PI) / 180;
  return {
    areaM2: area * METERS_PER_DEGREE ** 2 * Math.cos(latitude),
    shape,
  };
}

export function findOverlaps(
  zones: DeliveryZone[],
  zoneId: string | null,
  boundary: ZoneBoundary,
): ZoneOverlap[] {
  return zones.flatMap((zone) => {
    if (!zone.active || zone.id === zoneId) return [];
    const overlap = overlapOf(boundary, zone.boundary);
    if (!overlap || overlap.areaM2 <= MAX_OVERLAP_AREA_M2) return [];
    return [{ zoneId: zone.id, zoneName: zone.name, ...overlap }];
  });
}

/** True only when the API would refuse the save for these overlaps. */
export function overlapBlocksSave(
  original: DeliveryZone | null,
  boundary: ZoneBoundary,
  active: boolean,
  overlaps: ZoneOverlap[],
): boolean {
  if (!active || overlaps.length === 0) return false;
  return !original?.active || boundaryChanged(original, boundary);
}
