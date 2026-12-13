import { test } from "node:test";
import assert from "node:assert/strict";
import type { Product } from "../../types/product.ts";
import { applyPhotoChange, photoErrorMessage, photoSrc, validatePhotoFile } from "./photo.ts";

const key = "a".repeat(64);
const saved = { id: "p1", name: "Bandeja", photo_key: null } as unknown as Product;
const fakeFile = { name: "plato.jpg" } as unknown as File;

function fakeApi(opts: { upload?: () => Promise<Product>; remove?: () => Promise<void> } = {}) {
  const calls: string[] = [];
  return {
    calls,
    api: {
      uploadPhoto: (id: string) => {
        calls.push(`upload ${id}`);
        return opts.upload ? opts.upload() : Promise.resolve({ ...saved, photo_key: key } as Product);
      },
      removePhoto: (id: string) => {
        calls.push(`remove ${id}`);
        return opts.remove ? opts.remove() : Promise.resolve();
      },
    },
  };
}

test("photoSrc: a product with a key points at the photo route, versioned by the key", () => {
  assert.equal(photoSrc({ id: "p1", photo_key: key }), `/api/products/p1/photo?v=${key}`);
});

test("photoSrc: a product without a key has no photo", () => {
  assert.equal(photoSrc({ id: "p1", photo_key: null }), null);
  assert.equal(photoSrc({ id: "p1" }), null);
});

test("validatePhotoFile: a 7 MB JPEG is too large", () => {
  assert.equal(validatePhotoFile({ size: 7 * 1024 * 1024, type: "image/jpeg" }), "La foto supera 5 MB");
});

test("validatePhotoFile: HEIC is refused", () => {
  assert.equal(validatePhotoFile({ size: 1024, type: "image/heic" }), "La foto debe ser JPG o PNG");
});

test("validatePhotoFile: a 1 MB PNG is fine", () => {
  assert.equal(validatePhotoFile({ size: 1024 * 1024, type: "image/png" }), null);
});

test("photoErrorMessage: maps each backend code", () => {
  assert.equal(photoErrorMessage("PHOTO_TOO_LARGE"), "La foto supera 5 MB");
  assert.equal(photoErrorMessage("PHOTO_UNSUPPORTED_TYPE"), "La foto debe ser JPG o PNG");
  assert.equal(photoErrorMessage("PHOTO_UNREADABLE"), "No se pudo leer la foto");
  assert.equal(photoErrorMessage("PHOTO_DIMENSIONS_TOO_LARGE"), "La foto es demasiado grande (máx. 8000 px por lado)");
  assert.equal(photoErrorMessage("SOMETHING_ELSE"), "No se pudo guardar la foto");
  assert.equal(photoErrorMessage(undefined), "No se pudo guardar la foto");
});

test("applyPhotoChange: keep calls nothing", async () => {
  const { api, calls } = fakeApi();
  assert.deepEqual(await applyPhotoChange(saved, { kind: "keep" }, api), { ok: true });
  assert.deepEqual(calls, []);
});

test("applyPhotoChange: replace uploads and returns the updated product", async () => {
  const { api, calls } = fakeApi();
  const result = await applyPhotoChange(saved, { kind: "replace", file: fakeFile }, api);
  assert.deepEqual(calls, ["upload p1"]);
  assert.equal(result.ok, true);
  assert.equal(result.product?.photo_key, key);
});

test("applyPhotoChange: remove removes the photo", async () => {
  const { api, calls } = fakeApi();
  assert.deepEqual(await applyPhotoChange(saved, { kind: "remove" }, api), { ok: true });
  assert.deepEqual(calls, ["remove p1"]);
});

test("applyPhotoChange: a refused upload keeps editing the saved product", async () => {
  const { api } = fakeApi({ upload: () => Promise.reject(new Error("La foto debe ser JPG o PNG")) });
  const result = await applyPhotoChange(saved, { kind: "replace", file: fakeFile }, api);
  assert.deepEqual(result, { ok: false, product: saved, error: "La foto debe ser JPG o PNG" });
});

test("applyPhotoChange: a failed removal keeps editing the saved product", async () => {
  const { api } = fakeApi({ remove: () => Promise.reject(new Error("No se pudo guardar la foto")) });
  const result = await applyPhotoChange(saved, { kind: "remove" }, api);
  assert.deepEqual(result, { ok: false, product: saved, error: "No se pudo guardar la foto" });
});
