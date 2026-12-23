import { test } from "node:test";
import assert from "node:assert/strict";
import {
  addCorner,
  borderPins,
  closeTrace,
  pickPin,
  switchSide,
  tracePath,
  undoCorner,
  type BorderPin,
  type BorderTrace,
} from "./borderTrace.ts";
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

const marinillaZones = [zone("marinilla", polygon(marinilla))];
const esteRing = box(-74.06, -74.02, 4.58, 4.62);
const boxZones = [
  zone("centro", polygon(centroRing, centroHole)),
  zone("este", polygon(esteRing)),
];

const OTHER_BORDER = "Ese pin es de otro borde. Elige uno del mismo borde.";
const SAME_PIN = "Elige un pin distinto al primero.";
const NO_CORNERS = "Agrega al menos una esquina.";
const SELF_CROSSING =
  "El contorno se cruza a sí mismo. Deshaz la última esquina o cambia de lado.";

function pinAt(zones: DeliveryZone[], [lng, lat]: Position): BorderPin {
  const pin = borderPins(zones).find((p) => p.position[0] === lng && p.position[1] === lat);
  assert.ok(pin, `no pin at ${lng},${lat}`);
  return pin;
}

function pick(zones: DeliveryZone[], trace: BorderTrace, position: Position): BorderTrace {
  const result = pickPin(trace, pinAt(zones, position), zones);
  assert.ok(result.ok, result.ok ? "" : result.error);
  return result.trace;
}

function between(zones: DeliveryZone[], a: Position, b: Position) {
  const trace = pick(zones, pick(zones, { step: "start" }, a), b);
  assert.ok(trace.step === "corners");
  return trace;
}

const pickError = (zones: DeliveryZone[], a: Position, b: Position): string => {
  const result = pickPin(pick(zones, { step: "start" }, a), pinAt(zones, b), zones);
  return result.ok ? "" : result.error;
};

test("takes every pin between the two picked ones", () => {
  const trace = between(marinillaZones, marinilla[18], marinilla[25]);
  assert.deepEqual(tracePath(trace), marinilla.slice(18, 26));
  const reversed = between(marinillaZones, marinilla[25], marinilla[18]);
  assert.deepEqual(tracePath(reversed), marinilla.slice(18, 26).reverse());
});

test("switches to the other way around", () => {
  const trace = between(marinillaZones, marinilla[18], marinilla[25]);
  const other = switchSide(trace);
  const path = tracePath(other);
  assert.equal(path.length, 37);
  assert.deepEqual(path[0], marinilla[18]);
  assert.deepEqual(path[36], marinilla[25]);
  assert.deepEqual(tracePath(switchSide(other)), marinilla.slice(18, 26));
  const cornered = addCorner(trace, [-75.318, 6.171]);
  assert.deepEqual(switchSide(cornered), cornered);
});

test("goes through the ring's first position", () => {
  const trace = between(marinillaZones, marinilla[41], marinilla[1]);
  assert.deepEqual(tracePath(trace), [marinilla[41], marinilla[42], marinilla[0], marinilla[1]]);
});

test("closes into the neighbor of Marinilla", () => {
  let trace: BorderTrace = between(marinillaZones, marinilla[18], marinilla[25]);
  trace = addCorner(trace, [-75.318, 6.171]);
  trace = addCorner(trace, [-75.318, 6.1815]);
  assert.deepEqual(closeTrace(trace), { ok: true, boundary: polygon(neighbor) });
});

test("shared pins are one pin of every ring", () => {
  const outerOnly = [zone("centro", polygon(centroRing)), boxZones[1]];
  const pins = borderPins(outerOnly);
  assert.equal(pins.length, 6);
  const shared = pins.filter((p) => p.position[0] === -74.06);
  assert.equal(shared.length, 2);
  for (const pin of shared) {
    assert.deepEqual(pin.refs.map((r) => r.zoneId), ["centro", "este"]);
  }
  const trace = between(boxZones, [-74.1, 4.58], [-74.06, 4.58]);
  assert.deepEqual(tracePath(trace), [centroRing[0], centroRing[1]]);
});

test("offers the direct side, then each zone's, between shared pins", () => {
  const trace = between(boxZones, [-74.06, 4.58], [-74.06, 4.62]);
  assert.deepEqual(trace.sides, [
    [centroRing[1], centroRing[2]],
    [centroRing[1], centroRing[0], centroRing[3], centroRing[2]],
    [esteRing[0], esteRing[1], esteRing[2], esteRing[3]],
  ]);
});

test("refuses pins that cannot make a side", () => {
  assert.equal(pickError(boxZones, [-74.1, 4.58], [-74.02, 4.58]), OTHER_BORDER);
  assert.equal(pickError(boxZones, [-74.1, 4.58], [-74.085, 4.595]), OTHER_BORDER);
  assert.equal(pickError(boxZones, [-74.1, 4.58], [-74.1, 4.58]), SAME_PIN);
});

test("refuses to close without a corner or across itself", () => {
  const trace = between(boxZones, [-74.06, 4.58], [-74.06, 4.62]);
  assert.deepEqual(closeTrace(trace), { ok: false, error: NO_CORNERS });
  assert.deepEqual(closeTrace(addCorner(trace, [-74.06, 4.58])), { ok: false, error: NO_CORNERS });
  const crossed = addCorner(addCorner(trace, [-74.03, 4.58]), [-74.03, 4.62]);
  assert.deepEqual(closeTrace(crossed), { ok: false, error: SELF_CROSSING });
});

test("adds and removes corners", () => {
  const trace = between(boxZones, [-74.06, 4.58], [-74.06, 4.62]);
  assert.deepEqual(addCorner(trace, [-74.06, 4.62]), trace);
  const one = addCorner(trace, [-74.03, 4.63]);
  assert.deepEqual(addCorner(one, [-74.03, 4.63]), one);
  assert.deepEqual(undoCorner(one), trace);
  const snapped = pick(boxZones, trace, [-74.02, 4.62]);
  assert.ok(snapped.step === "corners");
  assert.deepEqual(snapped.corners, [[-74.02, 4.62]]);
});

test("closes along a border that repeats a pin", () => {
  const repeated = [centroRing[0], centroRing[1], [-74.06, 4.6], [-74.06, 4.6], ...centroRing.slice(2)] as Position[];
  const zones = [zone("centro", polygon(repeated))];
  let trace: BorderTrace = between(zones, [-74.06, 4.58], [-74.06, 4.62]);
  trace = addCorner(trace, [-74.02, 4.62]);
  trace = addCorner(trace, [-74.02, 4.58]);
  const closed = closeTrace(trace);
  assert.ok(closed.ok, closed.ok ? "" : closed.error);
  assert.deepEqual(closed.boundary.coordinates[0], [
    ...repeated.slice(1, 5),
    [-74.02, 4.62],
    [-74.02, 4.58],
    [-74.06, 4.58],
  ]);
});
