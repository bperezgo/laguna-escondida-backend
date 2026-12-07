"use client";

import { useMemo, useState } from "react";
import { Button, Input, Modal, Select, Table, Textarea } from "@/components/ui";
import { formatMoney } from "@/lib/format";
import type {
  CreateInvoiceNoteRequest,
  InvoiceForNotes,
  InvoiceNoteLineRequest,
} from "@/types/invoice-note";
import { CREDIT_CONCEPTS, DEBIT_CONCEPTS, TAX_OPTIONS } from "./labels";
import { noteTotals, type NoteLineInput } from "./noteTotals";

interface InvoiceNoteFormProps {
  invoice: InvoiceForNotes;
  kind: "credit" | "debit";
  onSubmit: (data: CreateInvoiceNoteRequest) => Promise<void>;
  onCancel: () => void;
  isLoading?: boolean;
  error?: string;
}

interface FreeLine {
  description: string;
  quantity: string;
  price: string;
  tax: string;
}

const EMPTY_LINE: FreeLine = { description: "", quantity: "1", price: "", tax: "none" };
const MIN_REASON = 5;
const MAX_REASON = 500;
const MAX_LINES = 100;
const MAX_PRICE = 1_000_000_000;

const money = (value: string | number) =>
  formatMoney(value, { minimumFractionDigits: 2, maximumFractionDigits: 2 });

function taxOf(key: string) {
  return TAX_OPTIONS.find((option) => option.value === key) ?? TAX_OPTIONS[0];
}

function validPrice(value: string): boolean {
  if (!/^\d+(\.\d{1,2})?$/.test(value.trim())) return false;
  const price = Number(value);
  return price > 0 && price <= MAX_PRICE;
}

function validQuantity(value: string): boolean {
  const quantity = Number(value);
  return /^\d+$/.test(value.trim()) && quantity >= 1 && quantity <= 10000;
}

export default function InvoiceNoteForm({
  invoice,
  kind,
  onSubmit,
  onCancel,
  isLoading = false,
  error,
}: InvoiceNoteFormProps) {
  const isCredit = kind === "credit";
  const concepts = isCredit ? CREDIT_CONCEPTS : DEBIT_CONCEPTS;
  const kindName = isCredit ? "nota crédito" : "nota débito";

  const [noteId] = useState(() => crypto.randomUUID());
  const [concept, setConcept] = useState("");
  const [reason, setReason] = useState("");
  const [quantities, setQuantities] = useState<number[]>(() => invoice.lines.map(() => 0));
  const [freeLines, setFreeLines] = useState<FreeLine[]>(() => (isCredit ? [] : [{ ...EMPTY_LINE }]));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [showConfirmation, setShowConfirmation] = useState(false);

  const sourcedLines = useMemo(
    () => (isCredit && invoice.lines_available ? invoice.lines : []),
    [isCredit, invoice.lines_available, invoice.lines]
  );

  const lineInputs = useMemo<NoteLineInput[]>(() => {
    const inputs: NoteLineInput[] = [];
    sourcedLines.forEach((line, i) => {
      const quantity = quantities[i] ?? 0;
      if (quantity < 1) return;
      const wholeLine = quantity === line.quantity && line.credited_quantity === 0;
      inputs.push({
        quantity,
        unitPriceWithTaxes: line.unit_price_with_taxes,
        vatRate: line.vat_rate,
        icoRate: line.ico_rate,
        grossWithTaxes: wholeLine ? line.total_with_taxes : undefined,
      });
    });
    for (const line of freeLines) {
      if (!validQuantity(line.quantity) || !validPrice(line.price)) continue;
      const tax = taxOf(line.tax);
      inputs.push({
        quantity: Number(line.quantity),
        unitPriceWithTaxes: line.price.trim(),
        vatRate: tax.vat_rate,
        icoRate: tax.ico_rate,
      });
    }
    return inputs;
  }, [sourcedLines, quantities, freeLines]);

  const totals = useMemo(() => noteTotals(lineInputs), [lineInputs]);
  const exceedsRemaining = isCredit && Number(totals.pay) > Number(invoice.remaining_credit);

  const validate = (): boolean => {
    const next: Record<string, string> = {};
    if (!concept) next.concept = "Selecciona un concepto";
    const trimmed = reason.trim();
    if (trimmed.length < MIN_REASON || trimmed.length > MAX_REASON) {
      next.reason = `El motivo debe tener entre ${MIN_REASON} y ${MAX_REASON} caracteres`;
    }
    freeLines.forEach((line, i) => {
      if (!line.description.trim() || line.description.trim().length > 200) {
        next[`free.${i}.description`] = "Descripción de 1 a 200 caracteres";
      }
      if (!validQuantity(line.quantity)) next[`free.${i}.quantity`] = "Cantidad entera de 1 a 10000";
      if (!validPrice(line.price)) next[`free.${i}.price`] = "Precio mayor a 0, con hasta 2 decimales";
    });
    const hasSourced = sourcedLines.some((_, i) => (quantities[i] ?? 0) >= 1);
    if (!hasSourced && freeLines.length === 0) {
      next.lines = "Agrega al menos una línea con cantidad y valor";
    }
    if (exceedsRemaining) {
      next.lines = "El valor supera lo que queda por acreditar en la factura.";
    }
    setErrors(next);
    return Object.keys(next).length === 0;
  };

  const buildRequest = (): CreateInvoiceNoteRequest => {
    const lines: InvoiceNoteLineRequest[] = [];
    sourcedLines.forEach((line, i) => {
      const quantity = quantities[i] ?? 0;
      if (quantity >= 1) lines.push({ source_line: line.index, quantity });
    });
    for (const line of freeLines) {
      const tax = taxOf(line.tax);
      lines.push({
        description: line.description.trim(),
        quantity: Number(line.quantity),
        unit_price_with_taxes: line.price.trim(),
        vat_rate: tax.vat_rate,
        ico_rate: tax.ico_rate,
      });
    }
    return {
      id: noteId,
      bill_id: invoice.bill_id,
      kind,
      discrepancy_code: Number(concept),
      reason: reason.trim(),
      lines,
    };
  };

  const handleReview = (e: React.FormEvent) => {
    e.preventDefault();
    if (validate()) setShowConfirmation(true);
  };

  const handleConfirm = async () => {
    setShowConfirmation(false);
    await onSubmit(buildRequest());
  };

  const updateFree = (index: number, patch: Partial<FreeLine>) =>
    setFreeLines((prev) => prev.map((line, i) => (i === index ? { ...line, ...patch } : line)));

  const sectionStyle = {
    paddingBottom: "1.25rem",
    borderBottom: "1px solid var(--color-border)",
    display: "flex",
    flexDirection: "column",
    gap: "1rem",
  } as const;

  const headingStyle = {
    margin: 0,
    fontSize: "1.1rem",
    fontWeight: 600,
    color: "var(--color-text-primary)",
  } as const;

  const shortCufe = invoice.cufe ? `${invoice.cufe.slice(0, 8)}…` : invoice.tascode;

  return (
    <>
      <Modal
        open
        onClose={onCancel}
        title={isCredit ? "Nota crédito" : "Nota débito"}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={onCancel} disabled={isLoading}>
              Cancelar
            </Button>
            <Button type="submit" form="invoice-note-form" disabled={isLoading}>
              Revisar nota
            </Button>
          </>
        }
      >
        <form
          id="invoice-note-form"
          onSubmit={handleReview}
          style={{ display: "flex", flexDirection: "column", gap: "1.25rem" }}
        >
          {error && (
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
              {error}
            </div>
          )}

          <div style={sectionStyle}>
            <h3 style={headingStyle}>Detalles de la nota</h3>
            <Select
              label="Concepto *"
              value={concept}
              error={errors.concept}
              onChange={(e) => setConcept(e.target.value)}
            >
              <option value="" disabled>
                Selecciona un concepto...
              </option>
              {concepts.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </Select>
            <Textarea
              label="Motivo *"
              rows={3}
              value={reason}
              maxLength={MAX_REASON}
              error={errors.reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Explica por qué se emite la nota"
            />
          </div>

          <div style={sectionStyle}>
            <h3 style={headingStyle}>Líneas</h3>
            {errors.lines && (
              <p style={{ margin: 0, color: "var(--color-danger)", fontSize: "0.875rem" }}>{errors.lines}</p>
            )}

            {isCredit && !invoice.lines_available && (
              <p style={{ margin: 0, color: "var(--color-text-secondary)", fontSize: "0.875rem" }}>
                Esta factura no conserva sus líneas: agrega líneas libres dentro de lo que queda por acreditar.
              </p>
            )}

            {sourcedLines.length > 0 && (
              <Table>
                <thead>
                  <tr>
                    <th>Línea de la factura</th>
                    <th data-numeric>Facturado</th>
                    <th data-numeric>Ya acreditado</th>
                    <th data-numeric>Precio</th>
                    <th style={{ width: "120px" }} data-numeric>
                      Cantidad
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {sourcedLines.map((line, i) => {
                    const available = line.quantity - line.credited_quantity;
                    return (
                      <tr key={line.index}>
                        <td>{line.description}</td>
                        <td data-numeric>{line.quantity}</td>
                        <td data-numeric>{line.credited_quantity}</td>
                        <td data-numeric>{money(line.unit_price_with_taxes)}</td>
                        <td data-numeric>
                          <Input
                            type="number"
                            min={0}
                            max={available}
                            step={1}
                            disabled={available <= 0}
                            value={quantities[i] || ""}
                            placeholder="0"
                            aria-label={`Cantidad a acreditar de ${line.description}`}
                            onChange={(e) => {
                              const parsed = parseInt(e.target.value, 10) || 0;
                              const capped = Math.min(Math.max(parsed, 0), Math.max(available, 0));
                              setQuantities((prev) => prev.map((q, j) => (j === i ? capped : q)));
                            }}
                          />
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </Table>
            )}

            {freeLines.length > 0 && (
              <Table>
                <thead>
                  <tr>
                    <th>Descripción *</th>
                    <th style={{ width: "100px" }} data-numeric>
                      Cantidad *
                    </th>
                    <th style={{ width: "150px" }} data-numeric>
                      Precio con impuestos *
                    </th>
                    <th style={{ width: "150px" }}>Impuesto</th>
                    <th style={{ width: "90px" }}></th>
                  </tr>
                </thead>
                <tbody>
                  {freeLines.map((line, i) => (
                    <tr key={i}>
                      <td>
                        <Input
                          type="text"
                          maxLength={200}
                          value={line.description}
                          error={errors[`free.${i}.description`]}
                          aria-label="Descripción"
                          onChange={(e) => updateFree(i, { description: e.target.value })}
                        />
                      </td>
                      <td data-numeric>
                        <Input
                          type="number"
                          min={1}
                          max={10000}
                          step={1}
                          value={line.quantity}
                          error={errors[`free.${i}.quantity`]}
                          aria-label="Cantidad"
                          onChange={(e) => updateFree(i, { quantity: e.target.value })}
                        />
                      </td>
                      <td data-numeric>
                        <Input
                          type="number"
                          min={0}
                          step="0.01"
                          value={line.price}
                          placeholder="0.00"
                          error={errors[`free.${i}.price`]}
                          aria-label="Precio con impuestos"
                          onChange={(e) => updateFree(i, { price: e.target.value })}
                        />
                      </td>
                      <td>
                        <Select
                          value={line.tax}
                          aria-label="Impuesto"
                          onChange={(e) => updateFree(i, { tax: e.target.value })}
                        >
                          {TAX_OPTIONS.map((option) => (
                            <option key={option.value} value={option.value}>
                              {option.label}
                            </option>
                          ))}
                        </Select>
                      </td>
                      <td>
                        <Button
                          type="button"
                          variant="danger"
                          size="sm"
                          onClick={() => setFreeLines((prev) => prev.filter((_, j) => j !== i))}
                        >
                          Eliminar
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </Table>
            )}

            <Button
              type="button"
              variant="primary"
              fullWidth
              disabled={freeLines.length >= MAX_LINES}
              onClick={() => setFreeLines((prev) => [...prev, { ...EMPTY_LINE }])}
            >
              Agregar línea
            </Button>
          </div>

          <div
            style={{
              padding: "1.25rem",
              backgroundColor: "var(--color-surface-hover)",
              borderRadius: "var(--radius-md)",
              border: "1px solid var(--color-border)",
              display: "grid",
              gridTemplateColumns: "repeat(3, 1fr)",
              gap: "1rem",
              textAlign: "center",
            }}
          >
            <div>
              <div style={{ fontSize: "0.875rem", color: "var(--color-text-muted)" }}>Base</div>
              <div style={{ fontSize: "1.25rem", fontWeight: 700 }}>{money(totals.total)}</div>
            </div>
            <div>
              <div style={{ fontSize: "0.875rem", color: "var(--color-text-muted)" }}>Impuestos</div>
              <div style={{ fontSize: "1.25rem", fontWeight: 700 }}>{money(totals.tax)}</div>
            </div>
            <div>
              <div style={{ fontSize: "0.875rem", color: "var(--color-primary)", fontWeight: 500 }}>Total de la nota</div>
              <div style={{ fontSize: "1.25rem", fontWeight: 700, color: "var(--color-primary)" }}>
                {money(totals.pay)}
              </div>
            </div>
            {isCredit && (
              <div style={{ gridColumn: "1 / -1", fontSize: "0.875rem", color: "var(--color-text-secondary)" }}>
                Queda por acreditar: {money(invoice.remaining_credit)}
              </div>
            )}
          </div>
        </form>
      </Modal>

      {showConfirmation && (
        <Modal
          open
          onClose={() => setShowConfirmation(false)}
          title="Confirmar nota"
          size="sm"
          footer={
            <>
              <Button variant="secondary" onClick={() => setShowConfirmation(false)}>
                Cancelar
              </Button>
              <Button type="button" onClick={handleConfirm} disabled={isLoading}>
                {isLoading ? "Emitiendo..." : "Emitir nota"}
              </Button>
            </>
          }
        >
          <p style={{ margin: 0, color: "var(--color-text-secondary)" }}>
            Vas a emitir una {kindName} por {money(totals.pay)} sobre la factura {shortCufe}. Esta acción se envía a la
            DIAN y no se puede deshacer.
          </p>
        </Modal>
      )}
    </>
  );
}
