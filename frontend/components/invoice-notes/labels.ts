import type { InvoiceNoteKind, InvoiceNoteStatus } from "../../types/invoice-note.ts";

export const CREDIT_CONCEPTS: { value: number; label: string }[] = [
  { value: 1, label: "Devolución parcial de bienes o no aceptación parcial del servicio" },
  { value: 2, label: "Anulación de factura electrónica" },
  { value: 3, label: "Rebaja o descuento parcial o total" },
  { value: 4, label: "Ajuste de precio" },
  { value: 5, label: "Otros" },
];

export const DEBIT_CONCEPTS: { value: number; label: string }[] = [
  { value: 1, label: "Intereses" },
  { value: 2, label: "Gastos por cobrar" },
  { value: 3, label: "Cambio del valor" },
  { value: 4, label: "Otros" },
];

export type NoteBadgeTone = "success" | "warning" | "danger" | "info" | "neutral";

export const STATUS_LABELS: Record<InvoiceNoteStatus, { label: string; tone: NoteBadgeTone }> = {
  pending: { label: "En proceso", tone: "warning" },
  accepted: { label: "Aceptada", tone: "success" },
  rejected: { label: "Rechazada", tone: "danger" },
};

export const KIND_LABELS: Record<InvoiceNoteKind, { label: string; tone: NoteBadgeTone }> = {
  credit: { label: "Nota crédito", tone: "info" },
  debit: { label: "Nota débito", tone: "neutral" },
  void: { label: "Anulación", tone: "danger" },
};

export const TAX_OPTIONS: { value: string; label: string; vat_rate: string; ico_rate: string }[] = [
  { value: "none", label: "Sin impuesto", vat_rate: "0", ico_rate: "0" },
  { value: "vat19", label: "IVA 19%", vat_rate: "0.19", ico_rate: "0" },
  { value: "vat5", label: "IVA 5%", vat_rate: "0.05", ico_rate: "0" },
  { value: "ico8", label: "INC 8%", vat_rate: "0", ico_rate: "0.08" },
];
