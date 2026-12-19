import type { OpeningWindow } from "./organizationSettings";

export type ReservationStatus =
  | "requested"
  | "confirmed"
  | "visited"
  | "declined"
  | "cancelled"
  | "no_show";

export type ReservationSource = "agent" | "phone" | "walk_in" | "staff";

export type Channel = "whatsapp" | "instagram" | "messenger" | "tiktok" | "web";

export interface ReservationAttribution {
  source?: string;
  ad_id?: string;
  clicked_at?: string;
  campaign_id?: string;
  campaign_name?: string;
}

export interface ReservationOrigin {
  channel?: Channel;
  channel_id?: string;
  conversation_id?: string;
  attribution?: ReservationAttribution;
}

export interface Reservation {
  id: string;
  contact_id: string;
  /** E.164, or null for a guest who gave no phone. */
  contact_phone: string | null;
  name: string;
  party_size: number;
  /** RFC 3339, UTC */
  starts_at: string;
  notes?: string;
  source: ReservationSource;
  status: ReservationStatus;
  decline_reason?: string;
  cancelled_by?: "customer" | "staff";
  visited_at?: string;
  origin: ReservationOrigin;
  created_at: string;
  updated_at: string;
}

export interface ReservationListResponse {
  reservations: Reservation[];
  total: number;
}

export type ReservationAction = "confirm" | "decline" | "cancel" | "visited" | "no-show";

/** What staff can create from the web; an agent request only comes from the agent. */
export interface CreateStaffReservationRequest {
  /** Omitted when the guest gave no number. */
  customer_phone?: string;
  name: string;
  party_size: number;
  /** RFC 3339 with the organization's offset. */
  starts_at: string;
  notes?: string;
  source: "phone" | "staff";
}

/** The agent's reservation hours, read by the staff form to warn about a time outside them. */
export interface ReservationHours {
  timezone: string;
  schedule: OpeningWindow[];
}
