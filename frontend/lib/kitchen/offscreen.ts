import type { OpenBillProductStatus } from "@/types/commandItem";
import { calculateRemainingMs } from "./countdown.ts";

export type OffscreenDirection = "above" | "below";

export interface OffscreenCard {
  id: string;
  temporal_identifier: string;
  direction: OffscreenDirection;
  items: { status: OpenBillProductStatus; priority: number; created_at: string }[];
}

export interface OffscreenSummary {
  count: number;
  target: {
    id: string;
    temporal_identifier: string;
    direction: OffscreenDirection;
    remainingMs: number;
  };
}

export function summarizeOffscreen(
  cards: OffscreenCard[],
  now: number
): OffscreenSummary | null {
  let count = 0;
  let target: OffscreenSummary["target"] | null = null;

  for (const card of cards) {
    const pending = card.items.filter((item) => item.status !== "completed");
    if (pending.length === 0) continue;
    count++;
    const remainingMs = Math.min(
      ...pending.map((item) => calculateRemainingMs(item.priority, item.created_at, now))
    );
    if (target === null || remainingMs < target.remainingMs) {
      target = {
        id: card.id,
        temporal_identifier: card.temporal_identifier,
        direction: card.direction,
        remainingMs,
      };
    }
  }

  return target === null ? null : { count, target };
}
