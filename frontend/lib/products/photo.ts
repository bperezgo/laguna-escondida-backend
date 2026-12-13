import type { Product } from "../../types/product.ts";

export const PHOTO_MAX_BYTES = 5_242_880;

const PHOTO_TYPES = ["image/jpeg", "image/png"];
const TOO_LARGE = "La foto supera 5 MB";
const WRONG_TYPE = "La foto debe ser JPG o PNG";

// The key in the URL changes with every new photo, so the browser can cache each URL for good.
export function photoSrc(product: { id: string; photo_key?: string | null }): string | null {
  return product.photo_key ? `/api/products/${product.id}/photo?v=${product.photo_key}` : null;
}

export function validatePhotoFile(file: { size: number; type: string }): string | null {
  if (file.size > PHOTO_MAX_BYTES) return TOO_LARGE;
  if (!PHOTO_TYPES.includes(file.type)) return WRONG_TYPE;
  return null;
}

export function photoErrorMessage(code: string | undefined): string {
  switch (code) {
    case "PHOTO_TOO_LARGE":
      return TOO_LARGE;
    case "PHOTO_UNSUPPORTED_TYPE":
      return WRONG_TYPE;
    case "PHOTO_UNREADABLE":
      return "No se pudo leer la foto";
    case "PHOTO_DIMENSIONS_TOO_LARGE":
      return "La foto es demasiado grande (máx. 8000 px por lado)";
    default:
      return "No se pudo guardar la foto";
  }
}

export type PhotoChange = { kind: "keep" } | { kind: "replace"; file: File } | { kind: "remove" };

export type PhotoChangeResult = { ok: true; product?: Product } | { ok: false; product: Product; error: string };

export interface PhotoApi {
  uploadPhoto(id: string, file: File): Promise<Product>;
  removePhoto(id: string): Promise<void>;
}

// A failure returns the saved product so the form keeps editing it: a retry is an update, never a second create.
export async function applyPhotoChange(saved: Product, change: PhotoChange, api: PhotoApi): Promise<PhotoChangeResult> {
  try {
    if (change.kind === "replace") {
      return { ok: true, product: await api.uploadPhoto(saved.id, change.file) };
    }
    if (change.kind === "remove") {
      await api.removePhoto(saved.id);
    }
    return { ok: true };
  } catch (err) {
    return { ok: false, product: saved, error: err instanceof Error ? err.message : photoErrorMessage(undefined) };
  }
}
