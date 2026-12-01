import { afterEach, test } from "node:test";
import assert from "node:assert/strict";
import { formatKitchenClock } from "./clock.ts";
import { resetFormatSettings, setFormatSettings } from "../format.ts";

afterEach(() => resetFormatSettings());

const bogota = { locale: "es-CO", currency: "COP", timeZone: "America/Bogota" };

test("device in another time zone shows the restaurant's time", () => {
  setFormatSettings(bogota);
  assert.match(formatKitchenClock("2026-11-30T01:42:00Z"), /^08:42\sp\.\s?m\.$/);
});

test("a 19:42 line reads 07:42 p. m.", () => {
  setFormatSettings(bogota);
  assert.match(formatKitchenClock("2026-11-30T00:42:00Z"), /^07:42\sp\.\s?m\.$/);
});
