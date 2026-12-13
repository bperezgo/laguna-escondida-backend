"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Badge, Button, Modal, Table, Textarea } from "@/components/ui";
import buttonStyles from "@/components/ui/Button.module.css";
import { PermissionGate } from "@/components/permissions";
import { PERMISSIONS } from "@/lib/permissions";
import { InvoiceNoteApiError, invoiceNotesApi } from "@/lib/api/invoiceNotes";
import { NUMERIC_DATE_TIME, formatDateTime, formatMoney } from "@/lib/format";
import type { CreateInvoiceNoteRequest, InvoiceForNotes, InvoiceNote } from "@/types/invoice-note";
import InvoiceNoteForm from "./InvoiceNoteForm";
import { KIND_LABELS, STATUS_LABELS } from "./labels";
import { noteErrorMessage } from "./noteErrors";

const PAGE_SIZE = 20;
const MIN_REASON = 5;
const MAX_REASON = 500;

const money = (value: string | number) =>
  formatMoney(value, { minimumFractionDigits: 2, maximumFractionDigits: 2 });

interface LoadResult {
  key: string;
  notes: InvoiceNote[];
  total: number;
  invoice: InvoiceForNotes | null;
  error: string;
}

function errorText(err: unknown, fallback: string): string {
  if (err instanceof InvoiceNoteApiError) return noteErrorMessage(err.status, err.body);
  return err instanceof Error ? err.message : fallback;
}

export default function InvoiceNotesPageClient({ billId }: { billId?: string }) {
  const [page, setPage] = useState(1);
  const [reloads, setReloads] = useState(0);
  const [result, setResult] = useState<LoadResult | null>(null);
  const [success, setSuccess] = useState("");

  const [formKind, setFormKind] = useState<"credit" | "debit" | null>(null);
  const [formLoading, setFormLoading] = useState(false);
  const [formError, setFormError] = useState("");

  const [voidId, setVoidId] = useState<string | null>(null);
  const [voidReason, setVoidReason] = useState("");
  const [voidLoading, setVoidLoading] = useState(false);
  const [voidError, setVoidError] = useState("");

  const loadKey = `${billId ?? ""}|${page}|${reloads}`;

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const [list, detail] = await Promise.all([
          invoiceNotesApi.list({ bill_id: billId, page, page_size: PAGE_SIZE }),
          billId ? invoiceNotesApi.invoice(billId) : Promise.resolve(null),
        ]);
        if (!cancelled) {
          setResult({ key: loadKey, notes: list.items ?? [], total: list.total_count ?? 0, invoice: detail, error: "" });
        }
      } catch (err) {
        if (!cancelled) {
          setResult({ key: loadKey, notes: [], total: 0, invoice: null, error: errorText(err, "Error al obtener las notas") });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [billId, page, loadKey]);

  const loading = result?.key !== loadKey;
  const notes = result?.notes ?? [];
  const total = result?.total ?? 0;
  const invoice = result?.invoice ?? null;
  const error = result?.error ?? "";
  const reload = () => setReloads((n) => n + 1);

  const showSuccess = (message: string) => {
    setSuccess(message);
    setTimeout(() => setSuccess(""), 4000);
  };

  const handleCreate = async (data: CreateInvoiceNoteRequest) => {
    setFormLoading(true);
    setFormError("");
    try {
      await invoiceNotesApi.create(data);
      setFormKind(null);
      showSuccess("Nota enviada a la DIAN. Queda en proceso hasta que la acepte.");
      reload();
    } catch (err) {
      setFormError(errorText(err, "Error al emitir la nota"));
    } finally {
      setFormLoading(false);
    }
  };

  const openVoid = () => {
    setVoidId(crypto.randomUUID());
    setVoidReason("");
    setVoidError("");
  };

  const reasonLength = voidReason.trim().length;
  const voidReasonValid = reasonLength >= MIN_REASON && reasonLength <= MAX_REASON;

  const handleVoid = async () => {
    if (!invoice || !voidId || !voidReasonValid) return;
    setVoidLoading(true);
    setVoidError("");
    try {
      await invoiceNotesApi.void({ id: voidId, bill_id: invoice.bill_id, reason: voidReason.trim() });
      setVoidId(null);
      showSuccess("Anulación enviada a la DIAN. Queda en proceso hasta que la acepte.");
      reload();
    } catch (err) {
      setVoidError(errorText(err, "Error al anular la factura"));
    } finally {
      setVoidLoading(false);
    }
  };

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const cardStyle = {
    backgroundColor: "var(--color-surface)",
    padding: "1.5rem",
    borderRadius: "var(--radius-md)",
    border: "1px solid var(--color-border)",
    marginBottom: "1.5rem",
  } as const;

  return (
    <div style={{ minHeight: "100vh", backgroundColor: "var(--color-bg)", padding: "2rem" }}>
      <div style={{ maxWidth: "1200px", margin: "0 auto" }}>
        <div style={{ marginBottom: "2rem" }}>
          <h1 style={{ margin: 0, fontSize: "2rem", fontWeight: "bold", color: "var(--color-text-primary)" }}>
            Notas crédito y débito
          </h1>
          <p style={{ margin: "0.5rem 0 0 0", color: "var(--color-text-secondary)" }}>
            {billId ? (
              <>
                Notas de una factura. <Link href="/invoice-notes">Ver todas las notas</Link>
              </>
            ) : (
              <>
                Para emitir una nota crédito, una nota débito o anular una factura, búscala en{" "}
                <Link href="/invoices">Facturas</Link> y usa el enlace <strong>Notas</strong> de su fila.
              </>
            )}
          </p>
        </div>

        {success && (
          <div
            style={{
              padding: "1rem",
              backgroundColor: "var(--color-success-light)",
              color: "var(--color-success)",
              border: "1px solid var(--color-success)",
              borderRadius: "var(--radius-sm)",
              marginBottom: "1.5rem",
            }}
          >
            <strong>Éxito:</strong> {success}
          </div>
        )}

        {error && (
          <div
            role="alert"
            style={{
              padding: "1rem",
              backgroundColor: "var(--color-danger-light)",
              color: "var(--color-danger)",
              border: "1px solid var(--color-danger)",
              borderRadius: "var(--radius-sm)",
              marginBottom: "1.5rem",
            }}
          >
            <strong>Error:</strong> {error}
          </div>
        )}

        {invoice && (
          <div style={cardStyle}>
            <div style={{ display: "flex", justifyContent: "space-between", flexWrap: "wrap", gap: "1rem" }}>
              <div>
                <h2 style={{ margin: "0 0 0.25rem 0", fontSize: "1.25rem", color: "var(--color-text-primary)" }}>
                  Factura{" "}
                  {invoice.voided && (
                    <Badge tone="danger" dot={false}>
                      Anulada
                    </Badge>
                  )}
                </h2>
                <div
                  title={invoice.cufe}
                  style={{ fontSize: "0.75rem", color: "var(--color-text-secondary)", wordBreak: "break-all" }}
                >
                  CUFE {invoice.cufe}
                </div>
              </div>
              <PermissionGate permission={PERMISSIONS.INVOICE_NOTES_CREATE}>
                <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
                  <Button
                    onClick={() => {
                      setFormError("");
                      setFormKind("credit");
                    }}
                    disabled={invoice.voided}
                  >
                    Nota crédito
                  </Button>
                  <Button
                    variant="secondary"
                    onClick={() => {
                      setFormError("");
                      setFormKind("debit");
                    }}
                    disabled={invoice.voided}
                  >
                    Nota débito
                  </Button>
                  <Button variant="danger" onClick={openVoid} disabled={invoice.voided}>
                    Anular factura
                  </Button>
                </div>
              </PermissionGate>
            </div>
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))",
                gap: "1rem",
                marginTop: "1rem",
              }}
            >
              <div>
                <div style={{ fontSize: "0.875rem", color: "var(--color-text-muted)" }}>Pagado</div>
                <strong>{money(invoice.pay_amount)}</strong>
              </div>
              <div>
                <div style={{ fontSize: "0.875rem", color: "var(--color-text-muted)" }}>Acreditado</div>
                <strong>{money(invoice.credited_amount)}</strong>
              </div>
              <div>
                <div style={{ fontSize: "0.875rem", color: "var(--color-text-muted)" }}>Por acreditar</div>
                <strong>{money(invoice.remaining_credit)}</strong>
              </div>
            </div>
          </div>
        )}

        {loading && notes.length === 0 ? (
          <div style={{ ...cardStyle, textAlign: "center", color: "var(--color-text-secondary)" }}>
            Cargando notas...
          </div>
        ) : notes.length === 0 ? (
          error ? null : (
          <div style={{ ...cardStyle, textAlign: "center", color: "var(--color-text-secondary)" }}>
            {billId ? (
              "Esta factura todavía no tiene notas."
            ) : (
              <>
                Todavía no hay notas. Para emitir la primera, abre la factura desde{" "}
                <Link href="/invoices">Facturas</Link> y usa <strong>Notas</strong>.
              </>
            )}
          </div>
          )
        ) : (
          <>
            <div style={{ marginBottom: "0.75rem", fontSize: "0.875rem", color: "var(--color-text-secondary)" }}>
              Mostrando {notes.length} de {total} notas
            </div>
            <Table>
              <thead>
                <tr>
                  <th>Fecha</th>
                  <th>Tipo</th>
                  <th>Número</th>
                  <th>Motivo</th>
                  <th>Estado</th>
                  <th data-numeric>Valor</th>
                  <th style={{ textAlign: "center" }}>Documento</th>
                  {!billId && <th></th>}
                </tr>
              </thead>
              <tbody>
                {notes.map((note) => {
                  const kind = KIND_LABELS[note.kind];
                  const status = STATUS_LABELS[note.status];
                  return (
                    <tr key={note.id}>
                      <td>{formatDateTime(note.created_at, NUMERIC_DATE_TIME)}</td>
                      <td>
                        <Badge tone={kind.tone}>{kind.label}</Badge>
                      </td>
                      <td>{note.document_number || "—"}</td>
                      <td style={{ maxWidth: "260px" }}>{note.reason}</td>
                      <td>
                        <Badge tone={status.tone}>{status.label}</Badge>
                        {note.status === "rejected" && note.provider_message && (
                          <div style={{ fontSize: "0.75rem", color: "var(--color-danger)" }}>{note.provider_message}</div>
                        )}
                      </td>
                      <td data-numeric style={{ fontWeight: 600 }}>
                        {money(note.pay_amount)}
                      </td>
                      <td style={{ textAlign: "center" }}>
                        {note.document_url && /^https:\/\//i.test(note.document_url) ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => window.open(note.document_url!, "_blank", "noopener,noreferrer")}
                            title="Ver documento (PDF)"
                          >
                            PDF
                          </Button>
                        ) : (
                          <span style={{ color: "var(--color-text-muted)" }}>—</span>
                        )}
                      </td>
                      {!billId && (
                        <td>
                          <Link
                            href={`/invoice-notes?bill_id=${note.bill_id}`}
                            className={`${buttonStyles.btn} ${buttonStyles.secondary} ${buttonStyles.sm}`}
                            style={{ textDecoration: "none" }}
                          >
                            Ver factura
                            <span aria-hidden="true">→</span>
                          </Link>
                        </td>
                      )}
                    </tr>
                  );
                })}
              </tbody>
            </Table>

            {totalPages > 1 && (
              <div
                style={{
                  display: "flex",
                  justifyContent: "center",
                  alignItems: "center",
                  gap: "0.5rem",
                  marginTop: "1.5rem",
                }}
              >
                <Button variant="secondary" onClick={() => setPage(page - 1)} disabled={page === 1}>
                  Anterior
                </Button>
                <span style={{ padding: "0.5rem 1rem", fontSize: "0.875rem" }}>
                  Página {page} de {totalPages}
                </span>
                <Button variant="secondary" onClick={() => setPage(page + 1)} disabled={page === totalPages}>
                  Siguiente
                </Button>
              </div>
            )}
          </>
        )}

        {formKind && invoice && (
          <InvoiceNoteForm
            invoice={invoice}
            kind={formKind}
            onSubmit={handleCreate}
            onCancel={() => setFormKind(null)}
            isLoading={formLoading}
            error={formError}
          />
        )}

        {voidId && invoice && (
          <Modal
            open
            onClose={() => setVoidId(null)}
            title="Anular factura"
            size="sm"
            footer={
              <>
                <Button variant="secondary" onClick={() => setVoidId(null)} disabled={voidLoading}>
                  Cancelar
                </Button>
                <Button variant="danger" onClick={handleVoid} disabled={voidLoading || !voidReasonValid}>
                  {voidLoading ? "Anulando..." : "Anular factura"}
                </Button>
              </>
            }
          >
            <div style={{ display: "flex", flexDirection: "column", gap: "1rem" }}>
              {voidError && (
                <div
                  role="alert"
                  style={{
                    padding: "0.75rem 1rem",
                    backgroundColor: "var(--color-danger-light)",
                    color: "var(--color-danger)",
                    border: "1px solid var(--color-danger)",
                    borderRadius: "var(--radius-sm)",
                  }}
                >
                  {voidError}
                </div>
              )}
              <Textarea
                label="Motivo *"
                rows={3}
                value={voidReason}
                maxLength={MAX_REASON}
                onChange={(e) => setVoidReason(e.target.value)}
                helper={`Entre ${MIN_REASON} y ${MAX_REASON} caracteres`}
              />
              <p style={{ margin: 0, color: "var(--color-text-secondary)" }}>
                Vas a anular la factura completa por {money(invoice.pay_amount)}. Esta acción se envía a la DIAN y no se
                puede deshacer.
              </p>
            </div>
          </Modal>
        )}
      </div>
    </div>
  );
}
