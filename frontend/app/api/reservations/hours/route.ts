import { serverApiRequest } from "@/lib/api/server";
import type { ReservationHours } from "@/types/reservation";

// GET /api/reservations/hours - The weekly windows in which the agent may book
export async function GET() {
  return serverApiRequest<ReservationHours>("/reservations/hours");
}
