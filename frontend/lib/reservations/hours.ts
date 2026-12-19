import type { DayCode, OpeningWindow } from "../../types/organizationSettings.ts";
import { dayLabel, isPastMidnight, parseClock, sortSchedule } from "../deliveries/schedule.ts";

const WEEKDAYS: DayCode[] = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];
const DATE = /^\d{4}-\d{2}-\d{2}$/;

function weekdayOf(day: string): DayCode {
  const [y, m, d] = day.split("-").map(Number);
  return WEEKDAYS[new Date(Date.UTC(y, m - 1, d)).getUTCDay()];
}

/** Mirrors the backend's check on wall-clock `day` and `time`; a hint for staff, never a guard. */
export function scheduleWarning(
  schedule: OpeningWindow[],
  day: string,
  time: string,
): string | null {
  const minute = parseClock(time);
  if (minute === null || !DATE.test(day)) return null;
  const windows = schedule.filter(
    (w) => parseClock(w.opens) !== null && parseClock(w.closes) !== null,
  );
  if (windows.length === 0) return null;

  const weekday = weekdayOf(day);
  const previous = WEEKDAYS[(WEEKDAYS.indexOf(weekday) + 6) % 7];
  const inside = windows.some((w) => {
    const opens = parseClock(w.opens) as number;
    const closes = parseClock(w.closes) as number;
    if (w.day === weekday) return isPastMidnight(w) ? minute >= opens : minute >= opens && minute < closes;
    return w.day === previous && isPastMidnight(w) && minute < closes;
  });
  if (inside) return null;

  const today = sortSchedule(windows.filter((w) => w.day === weekday));
  if (today.length === 0) return "Ese día no hay horario de reservas";
  const ranges = today.map((w) => `${w.opens}–${w.closes}`).join(", ");
  return `Fuera del horario de reservas (${dayLabel(weekday)}: ${ranges})`;
}
