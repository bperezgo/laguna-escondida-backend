// A port of the backend's line math (bill.SplitLine) in integers, so the preview matches to the
// cent. The server stays authoritative and recomputes every amount.

export interface NoteLineInput {
  quantity: number;
  /** Tax-inclusive unit price, a decimal string. */
  unitPriceWithTaxes: string;
  /** A fraction as a decimal string: "0", "0.05", "0.19". */
  vatRate: string;
  /** "0" or "0.08". */
  icoRate: string;
  /** A whole invoice line is credited at the gross that was invoiced, not unit price × quantity. */
  grossWithTaxes?: string;
}

export interface SplitResult {
  total: string;
  vat: string;
  ico: string;
  tax: string;
  gross: string;
}

export interface NoteTotals {
  total: string;
  tax: string;
  pay: string;
}

const RATE_SCALE = BigInt(10000);
const TWO = BigInt(2);

function parseScaled(value: string, decimals: number): bigint {
  const match = /^(\d*)(?:\.(\d*))?$/.exec(value.trim());
  if (!match || (match[1] === "" && !match[2])) return BigInt(0);
  const fraction = (match[2] ?? "").padEnd(decimals, "0").slice(0, decimals);
  return BigInt((match[1] || "0") + fraction);
}

export function formatCents(cents: bigint): string {
  const digits = cents.toString().padStart(3, "0");
  return `${digits.slice(0, -2)}.${digits.slice(-2)}`;
}

function divideRounded(numerator: bigint, denominator: bigint): bigint {
  return (TWO * numerator + denominator) / (TWO * denominator);
}

function splitCents(gross: bigint, vatRate: string, icoRate: string) {
  const vatScaled = parseScaled(vatRate, 4);
  const icoScaled = parseScaled(icoRate, 4);
  const divisor = RATE_SCALE + vatScaled + icoScaled;
  const vat = divideRounded(gross * vatScaled, divisor);
  const ico = divideRounded(gross * icoScaled, divisor);
  return { vat, ico, base: gross - vat - ico };
}

export function splitLine(line: NoteLineInput): SplitResult {
  const gross =
    line.grossWithTaxes !== undefined
      ? parseScaled(line.grossWithTaxes, 2)
      : parseScaled(line.unitPriceWithTaxes, 2) * BigInt(Math.max(0, Math.trunc(line.quantity) || 0));
  const { vat, ico, base } = splitCents(gross, line.vatRate, line.icoRate);
  return {
    total: formatCents(base),
    vat: formatCents(vat),
    ico: formatCents(ico),
    tax: formatCents(vat + ico),
    gross: formatCents(gross),
  };
}

export function noteTotals(lines: NoteLineInput[]): NoteTotals {
  let total = BigInt(0);
  let tax = BigInt(0);
  for (const line of lines) {
    const split = splitLine(line);
    total += parseScaled(split.total, 2);
    tax += parseScaled(split.tax, 2);
  }
  return { total: formatCents(total), tax: formatCents(tax), pay: formatCents(total + tax) };
}
