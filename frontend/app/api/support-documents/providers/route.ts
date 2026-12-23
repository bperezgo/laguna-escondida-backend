import { NextResponse } from "next/server";
import { fallbackErrorResponse, serverApiRequest } from "@/lib/api/server";
import type { SupportDocumentProvidersResponse } from "@/types/support-document";

// GET /api/support-documents/providers - Get the providers of previous support documents
export async function GET() {
  const response = await serverApiRequest<SupportDocumentProvidersResponse>(
    "/support-documents/providers"
  );
  if (!response.ok) {
    return fallbackErrorResponse(response, "Failed to fetch support document providers");
  }
  const data = await response.json();
  return NextResponse.json(data);
}
