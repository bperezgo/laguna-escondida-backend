import { todayInBusinessTz } from "../format.ts";
import type {
  Channel,
  Reservation,
  ReservationAction,
  ReservationSource,
  ReservationStatus,
} from "../../types/reservation.ts";

export const STATUS_LABEL: Record<ReservationStatus, string> = {
  requested: "Por confirmar",
  confirmed: "Confirmada",
  visited: "Llegó",
  declined: "Rechazada",
  cancelled: "Cancelada",
  no_show: "No llegó",
};

export const SOURCE_LABEL: Record<ReservationSource, string> = {
  agent: "Agente",
  phone: "Teléfono",
  walk_in: "En el local",
  staff: "Personal",
};

export const CHANNEL_LABEL: Record<Channel, string> = {
  whatsapp: "WhatsApp",
  instagram: "Instagram",
  messenger: "Messenger",
  tiktok: "TikTok",
  web: "Web",
};

export function sourceLabel(r: Reservation): string {
  if (r.source !== "agent") return SOURCE_LABEL[r.source];
  return `${SOURCE_LABEL.agent} · ${CHANNEL_LABEL[r.origin.channel ?? "whatsapp"]}`;
}

export type StatusFilter = "all" | "requested" | "confirmed" | "visited" | "closed";

export const FILTER_LABEL: Record<StatusFilter, string> = {
  all: "Todas",
  requested: "Por confirmar",
  confirmed: "Confirmadas",
  visited: "Llegaron",
  closed: "No llegaron o canceladas",
};

const CLOSED: readonly ReservationStatus[] = ["declined", "cancelled", "no_show"];

export function matchesFilter(reservation: Reservation, filter: StatusFilter): boolean {
  if (filter === "all") return true;
  if (filter === "closed") return CLOSED.includes(reservation.status);
  return reservation.status === filter;
}

const DAY = /^\d{4}-\d{2}-\d{2}$/;

export function isDay(value: string | null | undefined): value is string {
  if (!value || !DAY.test(value)) return false;
  const parsed = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(parsed.getTime()) && parsed.toISOString().startsWith(value);
}

/** The business day (YYYY-MM-DD, organization timezone) a reservation starts on. */
export function businessDayOf(startsAt: string): string {
  return todayInBusinessTz(new Date(startsAt));
}

export function shiftDay(day: string, delta: number): string {
  const date = new Date(`${day}T12:00:00Z`);
  date.setUTCDate(date.getUTCDate() + delta);
  return date.toISOString().slice(0, 10);
}

function byStart(a: Reservation, b: Reservation): number {
  return a.starts_at === b.starts_at
    ? a.created_at.localeCompare(b.created_at)
    : new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime();
}

export function sortReservations(list: Reservation[]): Reservation[] {
  return [...list].sort(byStart);
}

/**
 * Applies a live change to the list shown for `day`: adds or replaces it when it starts that day,
 * and drops it otherwise. A change older than the one already shown is ignored.
 */
export function applyChange(list: Reservation[], changed: Reservation, day: string): Reservation[] {
  const current = list.find((r) => r.id === changed.id);
  if (current && new Date(current.updated_at) > new Date(changed.updated_at)) return list;
  const others = list.filter((r) => r.id !== changed.id);
  if (businessDayOf(changed.starts_at) !== day) return others;
  return sortReservations([...others, changed]);
}

/** How many past days of unanswered requests the queue keeps showing. */
export const OVERDUE_DAYS = 7;

/**
 * Keeps the queue of requests waiting for staff, every day from `fromDay` on, current with a change:
 * a request is added or replaced, anything else leaves the queue.
 */
export function applyPendingChange(list: Reservation[], changed: Reservation, fromDay: string): Reservation[] {
  return applyStatusChange(list, changed, fromDay, ["requested"]);
}

/** The statuses the "Todas" view lists: everything still ahead, answered or not. */
export const ACTIVE_STATUSES: readonly ReservationStatus[] = ["requested", "confirmed"];

/** Keeps the list of pending and confirmed reservations, every day from `fromDay` on, current with a change. */
export function applyActiveChange(list: Reservation[], changed: Reservation, fromDay: string): Reservation[] {
  return applyStatusChange(list, changed, fromDay, ACTIVE_STATUSES);
}

function applyStatusChange(
  list: Reservation[],
  changed: Reservation,
  fromDay: string,
  statuses: readonly ReservationStatus[]
): Reservation[] {
  const current = list.find((r) => r.id === changed.id);
  if (current && new Date(current.updated_at) > new Date(changed.updated_at)) return list;
  const others = list.filter((r) => r.id !== changed.id);
  if (!statuses.includes(changed.status) || businessDayOf(changed.starts_at) < fromDay) return others;
  return sortReservations([...others, changed]);
}

/** How early staff can mark a guest as arrived; the backend refuses sooner. */
const VISITABLE_BEFORE_MS = 60 * 60 * 1000;

/** How long past its start a reservation can wait for staff to mark whether the guest came. */
export const ATTENDANCE_OVERDUE_MS = 2 * 60 * 60 * 1000;

/** What staff can do with a reservation now; mirrors the backend's lifecycle. */
export function actionsFor(reservation: Reservation, now: number): ReservationAction[] {
  const start = new Date(reservation.starts_at).getTime();
  const started = start <= now;
  const near = start - VISITABLE_BEFORE_MS <= now;
  switch (reservation.status) {
    case "requested":
      // Once its time has come, a request is closed by what happened: the guest came or not.
      if (started) return ["visited", "no-show"];
      return near ? ["confirm", "visited", "decline", "cancel"] : ["confirm", "decline", "cancel"];
    case "confirmed":
      // Marking a no-show before the time would be a mistake the guest pays for.
      if (started) return ["visited", "no-show", "cancel"];
      return near ? ["visited", "cancel"] : ["cancel"];
    case "visited":
      return ["no-show"];
    case "no_show":
      return ["visited"];
    default:
      return [];
  }
}

/** A requested or confirmed reservation long past its start that nobody marked as visited or no-show. */
export function attendanceOverdue(reservation: Reservation, now: number): boolean {
  if (reservation.status !== "requested" && reservation.status !== "confirmed") return false;
  return now - new Date(reservation.starts_at).getTime() > ATTENDANCE_OVERDUE_MS;
}

/** A wa.me link for an E.164 phone, or null for a guest without one. */
export function whatsappLink(phone: string | null): string | null {
  if (!phone) return null;
  return `https://wa.me/${phone.replace(/\D/g, "")}`;
}

export interface ContactLinks {
  phone: string;
  tel: string;
  whatsapp: string;
}

/** How to reach the guest, or null when staff took the booking without a phone. */
export function contactLinks(reservation: Pick<Reservation, "contact_phone">): ContactLinks | null {
  const phone = reservation.contact_phone;
  if (!phone) return null;
  return { phone, tel: `tel:${phone}`, whatsapp: `https://wa.me/${phone.replace(/\D/g, "")}` };
}

/** A request whose time has come without an answer; changing it no longer messages the guest. */
export function isOverdue(reservation: Reservation, now: number): boolean {
  return reservation.status === "requested" && new Date(reservation.starts_at).getTime() <= now;
}

export interface DaySummary {
  reservations: number;
  pending: number;
  /** Guests expected or seated: confirmed and visited reservations. */
  guests: number;
}

export function summarize(list: Reservation[]): DaySummary {
  return list.reduce<DaySummary>(
    (sum, r) => ({
      reservations: sum.reservations + (CLOSED.includes(r.status) ? 0 : 1),
      pending: sum.pending + (r.status === "requested" ? 1 : 0),
      guests: sum.guests + (r.status === "confirmed" || r.status === "visited" ? r.party_size : 0),
    }),
    { reservations: 0, pending: 0, guests: 0 }
  );
}

const pad = (n: number) => String(n).padStart(2, "0");

function offsetMinutes(instant: number, timeZone: string): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).formatToParts(new Date(instant));
  const part = (type: Intl.DateTimeFormatPartTypes) =>
    Number(parts.find((p) => p.type === type)?.value ?? 0);
  const wall = Date.UTC(part("year"), part("month") - 1, part("day"), part("hour"), part("minute"), part("second"));
  return Math.round((wall - instant) / 60_000);
}

/** A wall-clock day and "HH:MM" in `timeZone`, as RFC 3339 with that zone's offset then. */
export function startsAtInZone(day: string, time: string, timeZone: string): string {
  const [year, month, date] = day.split("-").map(Number);
  const [hour, minute] = time.split(":").map(Number);
  const wall = Date.UTC(year, month - 1, date, hour, minute);
  // Twice, so a day that changes offset (DST) uses the offset in force at that time.
  const first = offsetMinutes(wall, timeZone);
  const offset = offsetMinutes(wall - first * 60_000, timeZone);
  const sign = offset < 0 ? "-" : "+";
  const abs = Math.abs(offset);
  return `${day}T${pad(hour)}:${pad(minute)}:00${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`;
}

/** Bookings start in the future and at most 60 days ahead (the backend's limits). */
export const MAX_DAYS_AHEAD = 60;
