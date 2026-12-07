import type {
  CreateInvoiceNoteRequest,
  InvoiceForNotes,
  InvoiceNote,
  InvoiceNoteFilters,
  InvoiceNoteListResponse,
  VoidInvoiceRequest,
} from "../../types/invoice-note.ts";
import type { ErrorBodyLike } from "./errorMessage.ts";

/** Keeps the backend's status, code and body so the page can pick the message for the code. */
export class InvoiceNoteApiError extends Error {
  status: number;
  code?: string;
  body: ErrorBodyLike;

  constructor(status: number, body: ErrorBodyLike) {
    super(body.error || `HTTP error! status: ${status}`);
    this.name = "InvoiceNoteApiError";
    this.status = status;
    this.code = body.code;
    this.body = body;
  }
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(`/api/invoice-notes${path}`, {
    ...options,
    headers: { "Content-Type": "application/json", ...options?.headers },
  });
  if (response.status === 401) {
    window.location.href = "/signin";
    throw new InvoiceNoteApiError(401, { error: "Unauthorized" });
  }
  if (!response.ok) {
    const body: ErrorBodyLike = await response.json().catch(() => ({}));
    throw new InvoiceNoteApiError(response.status, body);
  }
  return response.json();
}

export const invoiceNotesApi = {
  list(filters?: InvoiceNoteFilters): Promise<InvoiceNoteListResponse> {
    const params = new URLSearchParams();
    if (filters?.bill_id) params.set("bill_id", filters.bill_id);
    if (filters?.page) params.set("page", String(filters.page));
    if (filters?.page_size) params.set("page_size", String(filters.page_size));
    const query = params.toString();
    return request(query ? `?${query}` : "");
  },

  invoice(billId: string): Promise<InvoiceForNotes> {
    return request(`/invoices/${encodeURIComponent(billId)}`);
  },

  /** 201 for a new note, 200 when the id was already stored; both return the note. */
  create(data: CreateInvoiceNoteRequest): Promise<InvoiceNote> {
    return request("", { method: "POST", body: JSON.stringify(data) });
  },

  void(data: VoidInvoiceRequest): Promise<InvoiceNote> {
    return request("/void", { method: "POST", body: JSON.stringify(data) });
  },
};
