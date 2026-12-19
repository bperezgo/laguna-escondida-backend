import { test } from "node:test";
import assert from "node:assert/strict";
import type { OpeningWindow } from "../../types/organizationSettings.ts";
import { scheduleWarning } from "./hours.ts";

const saturday: OpeningWindow[] = [{ day: "sat", opens: "10:00", closes: "22:00" }];
const fridayNight: OpeningWindow[] = [{ day: "fri", opens: "18:00", closes: "02:00" }];
const outside = "Fuera del horario de reservas (Sábado: 10:00–22:00)";
const closedDay = "Ese día no hay horario de reservas";

// 2026-12-19 is a Saturday.
const cases: { name: string; schedule: OpeningWindow[]; day: string; time: string; want: string | null }[] = [
  { name: "empty schedule", schedule: [], day: "2026-12-19", time: "07:00", want: null },
  { name: "inside", schedule: saturday, day: "2026-12-19", time: "13:00", want: null },
  { name: "before opening", schedule: saturday, day: "2026-12-19", time: "07:00", want: outside },
  { name: "the closing minute", schedule: saturday, day: "2026-12-19", time: "22:00", want: outside },
  {
    name: "two windows",
    schedule: [
      { day: "sat", opens: "19:00", closes: "23:00" },
      { day: "sat", opens: "12:00", closes: "15:00" },
    ],
    day: "2026-12-19",
    time: "16:00",
    want: "Fuera del horario de reservas (Sábado: 12:00–15:00, 19:00–23:00)",
  },
  { name: "closed day", schedule: saturday, day: "2026-12-21", time: "13:00", want: closedDay },
  { name: "past midnight, early hours", schedule: fridayNight, day: "2026-12-19", time: "01:00", want: null },
  { name: "past midnight, same day", schedule: fridayNight, day: "2026-12-18", time: "23:00", want: null },
  { name: "after a past-midnight window", schedule: fridayNight, day: "2026-12-19", time: "03:00", want: closedDay },
  {
    name: "unparseable only",
    schedule: [{ day: "sat", opens: "25:00", closes: "26:00" }],
    day: "2026-12-19",
    time: "07:00",
    want: null,
  },
  { name: "time being typed", schedule: saturday, day: "2026-12-19", time: "", want: null },
  { name: "bad day", schedule: saturday, day: "", time: "07:00", want: null },
];

for (const c of cases) {
  test(`scheduleWarning: ${c.name}`, () => {
    assert.equal(scheduleWarning(c.schedule, c.day, c.time), c.want);
  });
}
