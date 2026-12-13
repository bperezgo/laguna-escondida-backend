export type InvoiceNoteKind = "credit" | "debit" | "void";

export type InvoiceNoteStatus = "pending" | "accepted" | "rejected";

/** Amounts are decimal strings, as the backend sends them. */
export interface InvoiceNoteLine {
  source_line: number | null;
  description: string;
  code: string;
  quantity: number;
  unit_price_with_taxes: string;
  vat_rate: string;
  ico_rate: string;
  total: string;
  tax_amount: string;
}

export interface InvoiceNote {
  id: string;
  bill_id: string;
  kind: InvoiceNoteKind;
  discrepancy_code: number | null;
  reason: string;
  status: InvoiceNoteStatus;
  document_number: string;
  cude: string;
  tascode: string;
  total_amount: string;
  tax_amount: string;
  pay_amount: string;
  lines: InvoiceNoteLine[];
  document_url: string | null;
  provider_message: string | null;
  created_by: string;
  created_at: string;
}

export interface InvoiceNoteListResponse {
  items: InvoiceNote[];
  total_count: number;
  page: number;
  page_size: number;
}

export interface InvoiceNoteFilters {
  bill_id?: string;
  page?: number;
  page_size?: number;
}

export interface InvoiceLineForNotes {
  /** The value to send as source_line. */
  index: number;
  description: string;
  code: string;
  quantity: number;
  credited_quantity: number;
  unit_price_with_taxes: string;
  vat_rate: string;
  ico_rate: string;
  total_with_taxes: string;
}

export interface InvoiceForNotes {
  bill_id: string;
  tascode: string;
  cufe: string;
  pay_amount: string;
  credited_amount: string;
  remaining_credit: string;
  voided: boolean;
  lines_available: boolean;
  lines: InvoiceLineForNotes[];
}

/** A line of a credit note takes the invoice's description and price from source_line; the rest is free-form. */
export interface InvoiceNoteLineRequest {
  source_line?: number;
  quantity: number;
  description?: string;
  code?: string;
  unit_price_with_taxes?: string;
  vat_rate?: string;
  ico_rate?: string;
}

export interface CreateInvoiceNoteRequest {
  id: string;
  bill_id: string;
  kind: "credit" | "debit";
  discrepancy_code: number;
  reason: string;
  lines: InvoiceNoteLineRequest[];
}

export interface VoidInvoiceRequest {
  id: string;
  bill_id: string;
  reason: string;
}
