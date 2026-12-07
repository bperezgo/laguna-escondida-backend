import { NextRequest, NextResponse } from "next/server";
import { serverApiPassthrough } from "@/lib/api/server";

// POST /api/invoice-notes/void - Void a whole invoice
export async function POST(request: NextRequest) {
  const body = await request.json().catch(() => null);
  if (body === null) {
    return NextResponse.json({ error: "Invalid request body", code: "invalid_request" }, { status: 400 });
  }
  return serverApiPassthrough("/invoice-notes/void", { method: "POST", body: JSON.stringify(body) });
}
