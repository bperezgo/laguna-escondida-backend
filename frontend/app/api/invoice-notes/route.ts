import { NextRequest, NextResponse } from "next/server";
import { serverApiPassthrough } from "@/lib/api/server";

// GET /api/invoice-notes - List notes, optionally of one invoice
export async function GET(request: NextRequest) {
  const incoming = request.nextUrl.searchParams;
  const params = new URLSearchParams();
  for (const name of ["bill_id", "page", "page_size"]) {
    const value = incoming.get(name);
    if (value) params.set(name, value);
  }
  const query = params.toString();
  return serverApiPassthrough(query ? `/invoice-notes?${query}` : "/invoice-notes");
}

// POST /api/invoice-notes - Issue a credit or debit note
export async function POST(request: NextRequest) {
  const body = await request.json().catch(() => null);
  if (body === null) {
    return NextResponse.json({ error: "Invalid request body", code: "invalid_request" }, { status: 400 });
  }
  return serverApiPassthrough("/invoice-notes", { method: "POST", body: JSON.stringify(body) });
}
