import { formatTime, inBusinessTimeZone } from "../format.ts";

export function formatKitchenClock(value: string): string {
  return formatTime(
    value,
    inBusinessTimeZone({ hour: "2-digit", minute: "2-digit", hour12: true })
  );
}
