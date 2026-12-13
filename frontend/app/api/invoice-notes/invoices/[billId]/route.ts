import { NextRequest } from "next/server";
import { serverApiPassthrough } from "@/lib/api/server";

// GET /api/invoice-notes/invoices/:billId - An invoice's credit position and invoiced lines
export async function GET(
  _request: NextRequest,
  { params }: { params: Promise<{ billId: string }> }
) {
  const { billId } = await params;
  return serverApiPassthrough(`/invoice-notes/invoices/${encodeURIComponent(billId)}`);
}
