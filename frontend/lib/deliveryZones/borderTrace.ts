import type {
  DeliveryZone,
  Position,
  ZoneBoundary,
} from "@/types/deliveryZone";
import { polygonsOf } from "./geojson.ts";

export interface RingRef {
  zoneId: string;
  polygon: number;
  ring: number;
  index: number;
}

export interface BorderPin {
  position: Position;
  refs: RingRef[];
}

export type BorderTrace =
  | { step: "start" }
  | { step: "end"; start: BorderPin }
  | {
      step: "corners";
      start: BorderPin;
      end: BorderPin;
      sides: Position[][];
      side: number;
      corners: Position[];
    };

export type TraceResult =
  | { ok: true; trace: BorderTrace }
  | { ok: false; error: string };

type Corners = Extract<BorderTrace, { step: "corners" }>;

const NO_CORNERS = "Agrega al menos una esquina.";
const SELF_CROSSING =
  "El contorno se cruza a sí mismo. Deshaz la última esquina o cambia de lado.";

function samePosition(a: Position, b: Position): boolean {
  return a[0] === b[0] && a[1] === b[1];
}

export function borderPins(zones: DeliveryZone[]): BorderPin[] {
  const pins = new Map<string, BorderPin>();
  zones.forEach((zone) => {
    polygonsOf(zone.boundary).forEach((rings, polygon) => {
      rings.forEach((positions, ring) => {
        positions.slice(0, -1).forEach((position, index) => {
          const key = position.join(",");
          const pin = pins.get(key) ?? { position, refs: [] };
          pin.refs.push({ zoneId: zone.id, polygon, ring, index });
          pins.set(key, pin);
        });
      });
    });
  });
  return Array.from(pins.values());
}

/** Positions from one index of an open ring to another, both included. */
function walk(
  ring: Position[],
  from: number,
  to: number,
  direction: 1 | -1,
): Position[] {
  const path = [ring[from]];
  for (let i = from; i !== to; ) {
    i = (i + direction + ring.length) % ring.length;
    path.push(ring[i]);
  }
  return path;
}

function candidateSides(
  start: BorderPin,
  end: BorderPin,
  zones: DeliveryZone[],
): Position[][] {
  const scale = Math.cos((start.position[1] * Math.PI) / 180);
  const length = (path: Position[]) =>
    path
      .slice(1)
      .reduce(
        (sum, p, i) =>
          sum + Math.hypot((p[0] - path[i][0]) * scale, p[1] - path[i][1]),
        0,
      );

  // Array sort is stable, so this order also breaks the ties between lengths.
  const byAge = [...zones].sort(
    (a, b) => Date.parse(a.created_at) - Date.parse(b.created_at),
  );
  const paths = new Map<string, Position[]>();
  for (const zone of byAge) {
    for (const from of start.refs) {
      if (from.zoneId !== zone.id) continue;
      for (const to of end.refs) {
        if (
          to.zoneId !== from.zoneId ||
          to.polygon !== from.polygon ||
          to.ring !== from.ring
        ) {
          continue;
        }
        const ring = polygonsOf(zone.boundary)[from.polygon][from.ring].slice(
          0,
          -1,
        );
        for (const direction of [1, -1] as const) {
          const path = walk(ring, from.index, to.index, direction);
          paths.set(JSON.stringify(path), path);
        }
      }
    }
  }
  return Array.from(paths.values())
    .map((path) => ({ path, length: length(path) }))
    .sort((a, b) =>
      // Equal sides of two zones can differ by float noise.
      Math.abs(a.length - b.length) > 1e-9 ? a.length - b.length : 0,
    )
    .map(({ path }) => path);
}

export function pickPin(
  trace: BorderTrace,
  pin: BorderPin,
  zones: DeliveryZone[],
): TraceResult {
  if (trace.step === "start") {
    return { ok: true, trace: { step: "end", start: pin } };
  }
  if (trace.step === "corners") {
    return { ok: true, trace: addCorner(trace, pin.position) };
  }
  if (samePosition(trace.start.position, pin.position)) {
    return { ok: false, error: "Elige un pin distinto al primero." };
  }
  const sides = candidateSides(trace.start, pin, zones);
  if (sides.length === 0) {
    return {
      ok: false,
      error: "Ese pin es de otro borde. Elige uno del mismo borde.",
    };
  }
  return {
    ok: true,
    trace: {
      step: "corners",
      start: trace.start,
      end: pin,
      sides,
      side: 0,
      corners: [],
    },
  };
}

export function switchSide(trace: BorderTrace): BorderTrace {
  if (trace.step !== "corners" || trace.corners.length > 0) return trace;
  return { ...trace, side: (trace.side + 1) % trace.sides.length };
}

function cornersPath(trace: Corners): Position[] {
  return [...trace.sides[trace.side], ...trace.corners];
}

export function addCorner(
  trace: BorderTrace,
  position: Position,
): BorderTrace {
  if (trace.step !== "corners") return trace;
  const path = cornersPath(trace);
  if (samePosition(path[path.length - 1], position)) return trace;
  return { ...trace, corners: [...trace.corners, position] };
}

export function undoCorner(trace: BorderTrace): BorderTrace {
  if (trace.step !== "corners") return trace;
  return { ...trace, corners: trace.corners.slice(0, -1) };
}

export function tracePath(trace: BorderTrace): Position[] {
  if (trace.step === "start") return [];
  if (trace.step === "end") return [trace.start.position];
  return cornersPath(trace);
}

/** Which side of the line through a and b the point is on; 0 when on it. */
function orientation(a: Position, b: Position, p: Position): number {
  return Math.sign(
    (b[0] - a[0]) * (p[1] - a[1]) - (b[1] - a[1]) * (p[0] - a[0]),
  );
}

function withinSegment(a: Position, b: Position, p: Position): boolean {
  return (
    p[0] >= Math.min(a[0], b[0]) &&
    p[0] <= Math.max(a[0], b[0]) &&
    p[1] >= Math.min(a[1], b[1]) &&
    p[1] <= Math.max(a[1], b[1])
  );
}

function segmentsMeet(
  a: Position,
  b: Position,
  c: Position,
  d: Position,
): boolean {
  const o1 = orientation(a, b, c);
  const o2 = orientation(a, b, d);
  const o3 = orientation(c, d, a);
  const o4 = orientation(c, d, b);
  if (o1 * o2 < 0 && o3 * o4 < 0) return true;
  return (
    (o1 === 0 && withinSegment(a, b, c)) ||
    (o2 === 0 && withinSegment(a, b, d)) ||
    (o3 === 0 && withinSegment(c, d, a)) ||
    (o4 === 0 && withinSegment(c, d, b))
  );
}

function crossesItself(closed: Position[]): boolean {
  // A stored border may repeat a pin in a row; its zero-length side crosses nothing.
  const ring = closed.filter((p, i) => i === 0 || !samePosition(p, closed[i - 1]));
  const sides = ring.length - 1;
  for (let i = 0; i < sides; i++) {
    for (let j = i + 2; j < sides; j++) {
      if (i === 0 && j === sides - 1) continue;
      if (segmentsMeet(ring[i], ring[i + 1], ring[j], ring[j + 1])) return true;
    }
  }
  return false;
}

function hasNoArea(ring: Position[]): boolean {
  // Relative to the first position, to keep float error out of the sum.
  const [x0, y0] = ring[0];
  const twice = ring.slice(1).reduce((sum, [x, y], i) => {
    const [px, py] = ring[i];
    return sum + (px - x0) * (y - y0) - (x - x0) * (py - y0);
  }, 0);
  return Math.abs(twice) < 1e-14;
}

export function closeTrace(
  trace: BorderTrace,
):
  | { ok: true; boundary: ZoneBoundary }
  | { ok: false; error: string } {
  if (trace.step !== "corners") return { ok: false, error: NO_CORNERS };
  const side = trace.sides[trace.side];
  const corners = [...trace.corners];
  while (
    corners.length > 0 &&
    samePosition(corners[corners.length - 1], side[0])
  ) {
    corners.pop();
  }
  const ring: Position[] = [...side, ...corners, side[0]];
  const distinct = new Set(ring.map((p) => p.join(","))).size;
  if (corners.length === 0 || distinct < 3) {
    return { ok: false, error: NO_CORNERS };
  }
  if (crossesItself(ring) || hasNoArea(ring)) {
    return { ok: false, error: SELF_CROSSING };
  }
  return { ok: true, boundary: { type: "Polygon", coordinates: [ring] } };
}
