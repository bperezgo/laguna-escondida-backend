import { NextRequest, NextResponse } from "next/server";
import { serverApiRequest } from "@/lib/api/server";
import {
  transformProduct,
  transformProductListResponse,
} from "@/lib/api/transform";
import type {
  Product,
  CreateProductRequest,
  UpdateProductRequest,
  ProductListResponse,
} from "@/types/product";

// GET /api/products - Get all products (optionally filtered by ?product_type=)
export async function GET(request: NextRequest) {
  const productType = request.nextUrl.searchParams.get("product_type");
  const endpoint = productType
    ? `/products?product_type=${encodeURIComponent(productType)}`
    : "/products";
  const response = await serverApiRequest<ProductListResponse>(endpoint);
  if (!response.ok) {
    return NextResponse.json(
      { error: "Failed to fetch products" },
      { status: response.status }
    );
  }
  const data = await response.json();
  const transformed = transformProductListResponse(data);
  return NextResponse.json(transformed);
}

// POST /api/products - Create a new product
export async function POST(request: NextRequest) {
  try {
    const body: CreateProductRequest = await request.json();
    // serverApiRequest answers with a NextResponse: read its body, and pass a refusal through as is.
    const response = await serverApiRequest<unknown>("/products", {
      method: "POST",
      body: JSON.stringify(body),
    });
    const data = await response.json();
    if (!response.ok) return NextResponse.json(data, { status: response.status });
    return NextResponse.json(transformProduct(data), { status: response.status });
  } catch (error) {
    console.error("Error creating product:", error);
    return NextResponse.json(
      {
        error:
          error instanceof Error ? error.message : "Failed to create product",
      },
      { status: 500 }
    );
  }
}
