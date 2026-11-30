import type { OpenBillWithProducts } from "@/types/order";
import { formatTime, inBusinessTimeZone } from "../format.ts";

export interface OrderDetailLine {
  key: string;
  time: string | null;
  addedBy: string | null;
  quantity: number;
  productName: string;
  notes: string | null;
  choices: string[];
}

const UNTIMED = Number.POSITIVE_INFINITY;

const addedAt = (createdAt: string | undefined): number => {
  const ms = createdAt ? Date.parse(createdAt) : NaN;
  return Number.isNaN(ms) ? UNTIMED : ms;
};

// Sorted here too because an edge box on an older backend returns its lines unsorted.
export function orderDetailLines(openBill: OpenBillWithProducts): OrderDetailLine[] {
  return openBill.products
    .map((line) => ({ line, at: addedAt(line.created_at) }))
    .sort((a, b) => (a.at === b.at ? 0 : a.at < b.at ? -1 : 1))
    .map(({ line, at }) => ({
      key: line.open_bill_product_id,
      time:
        at === UNTIMED
          ? null
          : formatTime(at, inBusinessTimeZone({ hour: "2-digit", minute: "2-digit", hour12: true })),
      addedBy: line.created_by_name?.trim() || null,
      quantity: line.quantity,
      productName: line.product.name,
      notes: line.notes?.trim() || null,
      choices: (line.choices ?? []).map((c) => `${c.slot_name}: ${c.choice_name}`),
    }));
}
