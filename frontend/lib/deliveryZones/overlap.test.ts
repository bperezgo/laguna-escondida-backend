import { test } from "node:test";
import assert from "node:assert/strict";
import { findOverlaps, overlapBlocksSave, overlapOf } from "./overlap.ts";
import type { DeliveryZone, Position, ZoneBoundary } from "@/types/deliveryZone";

const box = (w: number, e: number, s: number, n: number): Position[] => [
  [w, s],
  [e, s],
  [e, n],
  [w, n],
  [w, s],
];
const polygon = (...rings: Position[][]): ZoneBoundary => ({
  type: "Polygon",
  coordinates: rings,
});
const zone = (id: string, boundary: ZoneBoundary, active = true): DeliveryZone => ({
  id,
  name: id,
  boundary,
  active,
  delivery_fee: "0",
  delivery_fee_base: "0",
  delivery_fee_ico: "0",
  delivery_fee_ico_rate: "0.08",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
});

const centroRing = box(-74.1, -74.06, 4.58, 4.62);
const centroHole = box(-74.085, -74.075, 4.595, 4.605);
const marinilla: Position[] = [
  [-75.351595, 6.171173], [-75.351595, 6.175903], [-75.350217, 6.176417], [-75.349797, 6.177228],
  [-75.349787, 6.185093], [-75.346819, 6.185093], [-75.346394, 6.183827], [-75.34499, 6.183122],
  [-75.344312, 6.181741], [-75.341415, 6.181497], [-75.340892, 6.180114], [-75.340209, 6.179722],
  [-75.337272, 6.179467], [-75.332476, 6.17982], [-75.331787, 6.180576], [-75.331694, 6.183297],
  [-75.328772, 6.183297], [-75.328234, 6.181921], [-75.32675, 6.181263], [-75.32675, 6.178413],
  [-75.329782, 6.178168], [-75.330354, 6.177188], [-75.330096, 6.174825], [-75.329375, 6.174346],
  [-75.32675, 6.174303], [-75.32675, 6.171386], [-75.328135, 6.170852], [-75.328777, 6.169421],
  [-75.331594, 6.16913], [-75.332447, 6.167584], [-75.33662, 6.167547], [-75.337278, 6.16717],
  [-75.337802, 6.165783], [-75.342559, 6.165783], [-75.342559, 6.170483], [-75.341103, 6.171129],
  [-75.34082, 6.172056], [-75.342415, 6.173143], [-75.342875, 6.174356], [-75.343534, 6.174734],
  [-75.346178, 6.174494], [-75.346596, 6.1738], [-75.346641, 6.171173], [-75.351595, 6.171173],
];
const neighbor: Position[] = [
  ...marinilla.slice(18, 26),
  [-75.318, 6.171],
  [-75.318, 6.1815],
  marinilla[18],
];

const centro = polygon(centroRing);
const half = polygon(box(-74.08, -74.04, 4.58, 4.62));
const este = polygon(box(-74.06, -74.02, 4.58, 4.62));

const area = (a: ZoneBoundary, b: ZoneBoundary): number => {
  const overlap = overlapOf(a, b);
  assert.ok(overlap);
  return overlap.areaM2;
};
const near = (actual: number, expected: number, tolerance: number, name: string) =>
  assert.ok(Math.abs(actual - expected) <= tolerance, `${name}: ${actual} != ${expected}`);

function verticalComb(): Position[] {
  const ring: Position[] = [[-74.1, 4.57]];
  for (let i = 0; i < 150; i++) {
    const x = -74.1 + 0.0002 * i;
    ring.push([x, 4.58], [x, 4.62], [x + 0.0001, 4.62], [x + 0.0001, 4.58]);
  }
  ring.push([-74.0701, 4.57], [-74.1, 4.57]);
  return ring;
}

function horizontalComb(): Position[] {
  const ring: Position[] = [[-74.11, 4.585]];
  for (let i = 0; i < 150; i++) {
    const y = 4.585 + 0.0002 * i;
    ring.push([-74.105, y], [-74.06, y], [-74.06, y + 0.0001], [-74.105, y + 0.0001]);
  }
  ring.push([-74.11, 4.6149], [-74.11, 4.585]);
  return ring;
}

test("measures the area shared with Centro", () => {
  const cases: [string, ZoneBoundary, number][] = [
    ["Half", half, 9881781],
    ["Este", este, 0],
    ["small sliver", polygon(box(-74.0600005, -74.02, 4.58, 4.59)), 62],
    ["large sliver", polygon(box(-74.060005, -74.02, 4.58, 4.59)), 618],
  ];
  for (const [name, boundary, expected] of cases) {
    near(area(boundary, centro), expected, 1, name);
    near(area(centro, boundary), expected, 1, `${name} swapped`);
  }
});

test("a hole and a shared border are not overlap", () => {
  near(area(polygon(centroHole), polygon(centroRing, centroHole)), 0, 1, "hole");
  near(area(polygon(neighbor), polygon(marinilla)), 0, 1, "Marinilla");
});

test("the shared region is given as trapezoids", () => {
  const overlap = overlapOf(half, centro);
  assert.ok(overlap);
  assert.ok(overlap.shape.length > 0);
  for (const ring of overlap.shape) assert.deepEqual(ring[0], ring[ring.length - 1]);
  const lngs = overlap.shape.flat().map((p) => p[0]);
  const lats = overlap.shape.flat().map((p) => p[1]);
  near(Math.min(...lngs), -74.08, 1e-9, "west");
  near(Math.max(...lngs), -74.06, 1e-9, "east");
  near(Math.min(...lats), 4.58, 1e-9, "south");
  near(Math.max(...lats), 4.62, 1e-9, "north");
});

test("gives up on outlines that are too complex", () => {
  assert.equal(overlapOf(polygon(horizontalComb()), polygon(verticalComb())), null);
});

// Mirrors slantedComb in the backend's overlap_cost_test.go.
function slantedComb(teeth: number, slope: number): ZoneBoundary {
  const ring: Position[] = [[-74.11, 4.58]];
  for (let i = 0; i < teeth; i++) {
    const y = 4.58 + 0.0001 * i;
    const rise = slope * (1 + i / teeth);
    ring.push([-74.1, y], [-74.05, y + rise], [-74.05, y + rise + 0.00005], [-74.1, y + 0.00005]);
  }
  ring.push([-74.11, 4.58 + 0.0001 * teeth], [-74.11, 4.58]);
  return polygon(ring);
}

test("gives up on dense outlines", () => {
  assert.equal(overlapOf(slantedComb(499, 0), slantedComb(499, 0.0004)), null);
});

test("holes that overlap each other are subtracted once", () => {
  const holed = polygon(centroRing, centroHole, box(-74.08, -74.07, 4.595, 4.605));
  near(area(polygon(box(-74.085, -74.07, 4.595, 4.605)), holed), 0, 1, "overlapping holes");
});

test("finds only active zones other than the edited one", () => {
  const zones = [
    zone("centro", centro),
    zone("draft", centro, false),
    zone("edited", centro),
    zone("este", este),
  ];
  const overlaps = findOverlaps(zones, "edited", half);
  assert.deepEqual(
    overlaps.map((o) => [o.zoneId, o.zoneName]),
    [
      ["centro", "centro"],
      ["este", "este"],
    ],
  );
  near(overlaps[0].areaM2, 9881781, 1, "centro");
  assert.ok(overlaps[0].shape.length > 0);
  assert.deepEqual(findOverlaps([zone("centro", centro)], null, este), []);
});

test("blocks saving only when the API would refuse", () => {
  const overlaps = findOverlaps([zone("centro", centro)], null, half);
  assert.equal(overlapBlocksSave(null, half, true, overlaps), true, "new");
  assert.equal(overlapBlocksSave(zone("z", este), half, true, overlaps), true, "redrawn");
  assert.equal(overlapBlocksSave(zone("z", half, false), half, true, overlaps), true, "activated");
  assert.equal(overlapBlocksSave(zone("z", half), half, true, overlaps), false, "unchanged");
  assert.equal(overlapBlocksSave(null, half, false, overlaps), false, "inactive draft");
  assert.equal(overlapBlocksSave(null, half, true, []), false, "no overlaps");
});
