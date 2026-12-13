import { NextRequest, NextResponse } from "next/server";
import { config } from "@/lib/config/config";
import { getAccessToken } from "@/lib/auth";

type Params = { params: Promise<{ id: string }> };

async function authHeaders(): Promise<Record<string, string>> {
  const token = await getAccessToken();
  return token ? { Authorization: `Bearer ${token}` } : {};
}

// The cloud answers with a redirect to a signed S3 URL; the box answers with the thumbnail itself.
export async function GET(_request: NextRequest, { params }: Params) {
  try {
    const { id } = await params;
    const response = await fetch(`${config.apiUrl}/products/${id}/photo`, {
      headers: await authHeaders(),
      redirect: "manual",
      cache: "no-store",
    });
    const location = response.headers.get("location");
    if (response.status >= 300 && response.status < 400 && location) {
      return NextResponse.redirect(location, { status: 302, headers: { "Cache-Control": "private, max-age=600" } });
    }
    if (response.status === 200) {
      return new NextResponse(response.body, {
        status: 200,
        headers: {
          "Content-Type": "image/jpeg",
          "Cache-Control": response.headers.get("cache-control") ?? "private, max-age=600",
        },
      });
    }
    return new NextResponse(null, { status: response.status });
  } catch (error) {
    console.error("Product photo lookup failed:", error);
    return new NextResponse(null, { status: 502 });
  }
}

export async function POST(request: NextRequest, { params }: Params) {
  try {
    const { id } = await params;
    const formData = await request.formData();
    const photo = formData.get("photo");
    if (!photo || !(photo instanceof File)) {
      return NextResponse.json({ error: "photo is required" }, { status: 400 });
    }
    const backendFormData = new FormData();
    backendFormData.append("photo", photo);

    const response = await fetch(`${config.apiUrl}/products/${id}/photo`, {
      method: "POST",
      headers: await authHeaders(),
      body: backendFormData,
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
      return NextResponse.json({ error: body.error || "Failed to save the photo", code: body.code }, { status: response.status });
    }
    return NextResponse.json(body);
  } catch (error) {
    console.error("Product photo upload failed:", error);
    return NextResponse.json({ error: "Failed to save the photo" }, { status: 500 });
  }
}

// fetch, not serverApiRequest: a 204 has no JSON body.
export async function DELETE(_request: NextRequest, { params }: Params) {
  try {
    const { id } = await params;
    const response = await fetch(`${config.apiUrl}/products/${id}/photo`, {
      method: "DELETE",
      headers: await authHeaders(),
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      return NextResponse.json({ error: body.error || "Failed to remove the photo" }, { status: response.status });
    }
    return new NextResponse(null, { status: 204 });
  } catch (error) {
    console.error("Product photo removal failed:", error);
    return NextResponse.json({ error: "Failed to remove the photo" }, { status: 500 });
  }
}
