"use client";

import { useEffect, useState } from "react";
import { payOrder } from "@/lib/api/orders";
import { getBillOwnerById } from "@/lib/api/billOwners";
import { useEdgeStatus } from "@/lib/edge/context";
import { useReceiptPrint } from "@/lib/hooks/useReceiptPrint";
import ReceiptPrintContent from "@/components/orders/ReceiptPrintContent";
import { calculateReceiptTotals, groupBillProducts } from "@/lib/orders/receipt";
import { isOrderActionPinRequired, ORDER_ACTION_PIN } from "@/lib/orders/actionPin";
import type { OpenBillWithProducts } from "@/types/order";
import type { PaymentType, PayOrderRequest } from "@/types/billOwner";
import { Button, Input, Modal, PinConfirmModal, Select } from "@/components/ui";
import { formatDateTime, formatMoney, formatNumber } from "@/lib/format";
import {
  computeCashChange,
  parseReceivedAmount,
  suggestCashAmounts,
} from "@/lib/orders/cashChange";

// Card payment types require internet (cleared by the bank in real time).
const CARD_PAYMENT_TYPES: PaymentType[] = ["credit_card", "debit_card"];
const isCardPaymentType = (type: PaymentType | "") =>
  CARD_PAYMENT_TYPES.includes(type as PaymentType);

interface PaymentModalProps {
  openBill: OpenBillWithProducts;
  onClose: () => void;
  onSuccess: () => void;
}

export default function PaymentModal({
  openBill,
  onClose,
  onSuccess,
}: PaymentModalProps) {
  const { isOffline } = useEdgeStatus();
  const { printRef, isPrinting, print } = useReceiptPrint(openBill);
  const [isPaying, setIsPaying] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Paying closes the bill and cannot be undone, so require a PIN before the
  // final submit fires.
  const [showPinConfirm, setShowPinConfirm] = useState(false);

  // Printing only works from a computer (browser print / edge printer), so the
  // "Imprimir Cuenta" button is hidden on the waitress phone (<768px) where it
  // would just be dead weight crowding the footer.
  const [isDesktop, setIsDesktop] = useState(false);
  useEffect(() => {
    const mq = window.matchMedia("(min-width: 768px)");
    const update = () => setIsDesktop(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  // Customer search and form
  const [customerId, setCustomerId] = useState("");
  const [isSearching, setIsSearching] = useState(false);
  const [customerName, setCustomerName] = useState("");
  const [customerEmail, setCustomerEmail] = useState("");
  const [customerPhone, setCustomerPhone] = useState("");
  const [customerAddress, setCustomerAddress] = useState("");
  const [customerIdentification, setCustomerIdentification] = useState("");
  const [customerIdentificationType, setCustomerIdentificationType] =
    useState("");

  // Payment type — no default. The cashier must consciously pick one so a bill
  // is never closed under a pre-selected method that doesn't match reality.
  const [paymentType, setPaymentType] = useState<PaymentType | "">("");

  // If we go offline while a card type is selected, clear it so submit can't
  // fire on a now-disabled option; the cashier re-picks a usable method.
  useEffect(() => {
    if (isOffline && isCardPaymentType(paymentType)) {
      setPaymentType("");
    }
  }, [isOffline, paymentType]);

  const [receivedInput, setReceivedInput] = useState("");

  const consolidated = groupBillProducts(openBill);
  const { subtotal, totalVAT, totalICO, deliveryFee, total } =
    calculateReceiptTotals(openBill);

  const isCash = paymentType === "cash";
  const cashChange = computeCashChange(
    total,
    isCash ? parseReceivedAmount(receivedInput) : null,
  );
  const isCashShort = cashChange.kind === "short";

  const handleSearchCustomer = async () => {
    if (!customerId.trim()) {
      setError("Por favor ingresa un ID de cliente");
      return;
    }

    setIsSearching(true);
    setError(null);
    try {
      const response = await getBillOwnerById(customerId);
      // Handle both wrapped and direct responses
      const billOwner = (response as any).bill_owner || (response as any);

      // Prefill form with customer data
      setCustomerName(billOwner.name || "");
      setCustomerEmail(billOwner.email || "");
      setCustomerPhone(billOwner.celphone || "");
      setCustomerAddress(billOwner.address || "");
      setCustomerIdentification(billOwner.id || ""); // id is the identification number
      setCustomerIdentificationType(billOwner.identification_type || "");
    } catch (err) {
      // Customer not found - form will remain empty for new entry
      setCustomerName("");
      setCustomerEmail("");
      setCustomerPhone("");
      setCustomerAddress("");
      setCustomerIdentification("");
      setCustomerIdentificationType("");
    } finally {
      setIsSearching(false);
    }
  };

  // Validate first, then gate on the PIN. Keeping the offline check here means
  // we never even prompt for a PIN on an invalid selection. Without a PIN
  // configured (cloud), pay immediately; with one (edge), open the gate.
  const requestPayment = () => {
    if (!paymentType) {
      setError("Selecciona un tipo de pago.");
      return;
    }
    if (isOffline && isCardPaymentType(paymentType)) {
      setError(
        "No se puede pagar con tarjeta sin conexión. Selecciona efectivo o transferencia.",
      );
      return;
    }
    if (isCashShort) {
      setError(
        `El efectivo recibido no alcanza: faltan ${formatMoney(cashChange.missing)}.`,
      );
      return;
    }
    setError(null);
    if (isOrderActionPinRequired) {
      setShowPinConfirm(true);
    } else {
      handlePayment();
    }
  };

  const handlePayment = async () => {
    // Defense in depth: never submit without a payment type (also narrows the
    // type so payment_type below is a concrete PaymentType).
    if (!paymentType) {
      setError("Selecciona un tipo de pago.");
      setShowPinConfirm(false);
      return;
    }
    // Defense in depth: never submit a card payment while offline.
    if (isOffline && isCardPaymentType(paymentType)) {
      setError(
        "No se puede pagar con tarjeta sin conexión. Selecciona efectivo o transferencia.",
      );
      setShowPinConfirm(false);
      return;
    }

    setIsPaying(true);
    setError(null);
    try {
      const paymentData: PayOrderRequest = {
        order_id: openBill.id,
        payment_type: paymentType,
      };

      // Add customer data if name is provided
      if (customerName.trim()) {
        paymentData.customer = {
          id: customerIdentification.trim(),
          document_type: customerIdentificationType.trim(),
          name: customerName.trim(),
          email: customerEmail.trim(),
        };
      }

      await payOrder(paymentData);
      onSuccess();
      onClose();
    } catch (err) {
      console.error("Error paying order:", err);
      setError(
        err instanceof Error ? err.message : "Failed to process payment",
      );
      // Drop back to the bill so the error banner is visible.
      setShowPinConfirm(false);
    } finally {
      setIsPaying(false);
    }
  };

  const sectionCard: React.CSSProperties = {
    padding: "1rem",
    backgroundColor: "var(--color-bg)",
    borderRadius: "var(--radius-md)",
    border: "1px solid var(--color-border)",
  };

  return (
    <>
    <Modal
      open
      onClose={onClose}
      title="Resumen de Cuenta"
      size="md"
      closeOnOverlay={!isPaying}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={isPaying}>
            Cerrar
          </Button>
          <Button
            variant="secondary"
            onClick={print}
            disabled={isPaying || isPrinting}
            leftIcon={
              <svg
                width="16"
                height="16"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <polyline points="6 9 6 2 18 2 18 9" />
                <path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2" />
                <rect x="6" y="14" width="12" height="8" />
              </svg>
            }
          >
            {isPrinting ? "Imprimiendo..." : "Imprimir Cuenta"}
          </Button>
          <Button onClick={requestPayment} disabled={isPaying || isCashShort}>
            {isPaying ? "Procesando..." : "Pagar y Cerrar Cuenta"}
          </Button>
        </>
      }
    >
      {/* Error Message */}
      {error && (
        <div
          style={{
            padding: "1rem",
            backgroundColor: "var(--color-danger-light)",
            border: "1px solid var(--color-danger)",
            borderRadius: "var(--radius-md)",
            color: "var(--color-danger)",
            marginBottom: "1rem",
          }}
        >
          {error}
        </div>
      )}

      {/* Bill Info */}
      <div style={{ ...sectionCard, marginBottom: "1.5rem" }}>
        <div
          style={{
            fontSize: "1.5rem",
            fontWeight: "bold",
            color: "var(--color-primary)",
            marginBottom: "0.5rem",
          }}
        >
          {openBill.temporal_identifier}
        </div>
        {openBill.descriptor && (
          <div
            style={{
              marginBottom: "0.5rem",
              color: "var(--color-text-secondary)",
            }}
          >
            {openBill.descriptor}
          </div>
        )}
        <div style={{ fontSize: "0.875rem", color: "var(--color-text-muted)" }}>
          <div>Creado por: {openBill.created_by?.name}</div>
          <div>Fecha: {formatDateTime(openBill.created_at)}</div>
        </div>
      </div>

      {/* Payment Type */}
      <div style={{ marginBottom: "1.5rem" }}>
        <Select
          label="Tipo de Pago *"
          value={paymentType}
          onChange={(e) => {
            const next = e.target.value as PaymentType | "";
            setPaymentType(next);
            if (next !== "cash") setReceivedInput("");
          }}
          disabled={isPaying}
        >
          <option value="" disabled>
            Selecciona un tipo de pago...
          </option>
          <option value="cash">Efectivo</option>
          <option value="credit_card" disabled={isOffline}>
            Tarjeta de Crédito{isOffline ? " (no disponible sin conexión)" : ""}
          </option>
          <option value="debit_card" disabled={isOffline}>
            Tarjeta de Débito{isOffline ? " (no disponible sin conexión)" : ""}
          </option>
          <option value="transfer_debit_bank">
            Transferencia Débito Bancaria
          </option>
          <option value="transfer_credit_bank">
            Transferencia Crédito Bancaria
          </option>
          <option value="transfer_debit_interbank">
            Transferencia Débito Interbancaria
          </option>
        </Select>
        {isOffline && (
          <p
            style={{
              margin: "0.5rem 0 0 0",
              fontSize: "0.8125rem",
              color: "var(--color-warning-text)",
            }}
          >
            Tarjeta no disponible — sin conexión. El cliente puede pagar por
            transferencia desde su teléfono.
          </p>
        )}
      </div>

      {isCash && (
        <div style={{ ...sectionCard, marginBottom: "1.5rem" }}>
          <Input
            label="Recibido (opcional)"
            inputMode="numeric"
            value={receivedInput}
            onChange={(e) => setReceivedInput(e.target.value)}
            placeholder="Monto que entrega el cliente..."
            disabled={isPaying}
          />
          <div
            style={{
              display: "flex",
              flexWrap: "wrap",
              gap: "0.5rem",
              marginTop: "0.75rem",
            }}
          >
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setReceivedInput(formatNumber(Math.round(total)))}
              disabled={isPaying}
            >
              Exacto
            </Button>
            {suggestCashAmounts(total).map((amount) => (
              <Button
                key={amount}
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => setReceivedInput(formatNumber(amount))}
                disabled={isPaying}
              >
                {formatMoney(amount)}
              </Button>
            ))}
          </div>
          {cashChange.kind === "change" && (
            <div
              style={{
                marginTop: "1rem",
                padding: "0.75rem 1rem",
                borderRadius: "var(--radius-md)",
                backgroundColor: "var(--color-success-bg)",
                color: "var(--color-success-text)",
                display: "flex",
                justifyContent: "space-between",
                alignItems: "baseline",
                flexWrap: "wrap",
                gap: "0.5rem",
              }}
            >
              <span style={{ fontWeight: 600 }}>Cambio</span>
              <span
                style={{
                  fontSize: "1.75rem",
                  fontWeight: "bold",
                  fontVariantNumeric: "tabular-nums",
                }}
              >
                {formatMoney(cashChange.amount)}
              </span>
            </div>
          )}
          {cashChange.kind === "short" && (
            <div
              style={{
                marginTop: "1rem",
                padding: "0.75rem 1rem",
                borderRadius: "var(--radius-md)",
                backgroundColor: "var(--color-danger-light)",
                border: "1px solid var(--color-danger)",
                color: "var(--color-danger)",
                fontWeight: "bold",
                fontSize: "1.25rem",
              }}
            >
              Faltan {formatMoney(cashChange.missing)}
            </div>
          )}
        </div>
      )}

      {/* Customer Search */}
      <div
        style={{
          marginBottom: "1.5rem",
          display: "flex",
          gap: "0.5rem",
          alignItems: "flex-end",
        }}
      >
        <div style={{ flex: 1 }}>
          <Input
            label="ID de Cliente (Opcional)"
            value={customerId}
            onChange={(e) => setCustomerId(e.target.value)}
            placeholder="Ingresa ID del cliente..."
            disabled={isPaying || isSearching}
          />
        </div>
        <Button
          type="button"
          variant="secondary"
          onClick={handleSearchCustomer}
          disabled={isPaying || isSearching}
        >
          {isSearching ? "Buscando..." : "Buscar"}
        </Button>
      </div>

      {/* Customer Form */}
      <div style={{ ...sectionCard, marginBottom: "1.5rem" }}>
        <h4
          style={{
            margin: "0 0 1rem 0",
            fontSize: "1rem",
            fontWeight: "bold",
            color: "var(--color-text-primary)",
          }}
        >
          Información del Cliente (Opcional)
        </h4>
        <div style={{ display: "flex", flexDirection: "column", gap: "1rem" }}>
          <Input
            label="Nombre"
            value={customerName}
            onChange={(e) => setCustomerName(e.target.value)}
            placeholder="Nombre del cliente..."
            disabled={isPaying}
          />
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "1fr 1fr",
              gap: "1rem",
            }}
          >
            <Input
              label="Correo Electrónico"
              type="email"
              value={customerEmail}
              onChange={(e) => setCustomerEmail(e.target.value)}
              placeholder="correo@ejemplo.com..."
              disabled={isPaying}
            />
            <Input
              label="Teléfono (opcional)"
              type="tel"
              value={customerPhone}
              onChange={(e) => setCustomerPhone(e.target.value)}
              placeholder="Número de teléfono..."
              disabled={isPaying}
            />
          </div>
          <Input
            label="Dirección (opcional)"
            value={customerAddress}
            onChange={(e) => setCustomerAddress(e.target.value)}
            placeholder="Dirección..."
            disabled={isPaying}
          />
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "1fr 1fr",
              gap: "1rem",
            }}
          >
            <Select
              label="Tipo de ID"
              value={customerIdentificationType}
              onChange={(e) => setCustomerIdentificationType(e.target.value)}
              disabled={isPaying}
            >
              <option value="">Seleccionar Tipo de ID...</option>
              <option value="CC">CC</option>
              <option value="NIT">NIT</option>
            </Select>
            <Input
              label="Identificación"
              value={customerIdentification}
              onChange={(e) => setCustomerIdentification(e.target.value)}
              placeholder="Número de ID..."
              disabled={isPaying}
            />
          </div>
        </div>
      </div>

      {/* Items */}
      <div style={{ marginBottom: "1.5rem" }}>
        <h3
          style={{
            margin: "0 0 1rem 0",
            fontSize: "1.1rem",
            fontWeight: "bold",
            color: "var(--color-text-primary)",
          }}
        >
          Artículos
        </h3>
        <div style={{ display: "flex", flexDirection: "column", gap: "1rem" }}>
          {consolidated.map(({ product, totalQuantity }) => {
            const itemTotal =
              parseFloat(product.total_price_with_taxes) * totalQuantity;
            return (
              <div key={product.id} style={sectionCard}>
                <div
                  style={{
                    display: "flex",
                    justifyContent: "space-between",
                    alignItems: "flex-start",
                  }}
                >
                  <div style={{ flex: 1 }}>
                    <div
                      style={{
                        fontWeight: "bold",
                        color: "var(--color-text-primary)",
                        marginBottom: "0.25rem",
                      }}
                    >
                      {product.name}
                    </div>
                    <div
                      style={{
                        fontSize: "0.875rem",
                        color: "var(--color-text-secondary)",
                      }}
                    >
                      ${product.total_price_with_taxes} × {totalQuantity}
                    </div>
                  </div>
                  <div
                    style={{
                      fontWeight: "bold",
                      fontSize: "1.1rem",
                      color: "var(--color-text-primary)",
                      fontVariantNumeric: "tabular-nums",
                    }}
                  >
                    ${itemTotal.toFixed(2)}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      </div>

      {/* Totals */}
      <div
        style={{
          padding: "1.5rem",
          backgroundColor: "var(--color-bg)",
          borderRadius: "var(--radius-md)",
          border: "1px solid var(--color-border)",
        }}
      >
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            marginBottom: "0.75rem",
            fontSize: "1rem",
          }}
        >
          <span style={{ color: "var(--color-text-secondary)" }}>
            Subtotal:
          </span>
          <span style={{ fontWeight: 500, color: "var(--color-text-primary)" }}>
            ${subtotal.toFixed(2)}
          </span>
        </div>
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            marginBottom: "0.75rem",
            fontSize: "1rem",
          }}
        >
          <span style={{ color: "var(--color-text-secondary)" }}>IVA:</span>
          <span style={{ fontWeight: 500, color: "var(--color-text-primary)" }}>
            ${totalVAT.toFixed(2)}
          </span>
        </div>
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            marginBottom: "1rem",
            fontSize: "1rem",
          }}
        >
          <span style={{ color: "var(--color-text-secondary)" }}>ICO:</span>
          <span style={{ fontWeight: 500, color: "var(--color-text-primary)" }}>
            ${totalICO.toFixed(2)}
          </span>
        </div>
        {deliveryFee > 0 && (
          <div
            style={{
              display: "flex",
              justifyContent: "space-between",
              marginBottom: "1rem",
              fontSize: "1rem",
            }}
          >
            <span style={{ color: "var(--color-text-secondary)" }}>Domicilio (incluye ICO):</span>
            <span style={{ fontWeight: 500, color: "var(--color-text-primary)" }}>
              ${deliveryFee.toFixed(2)}
            </span>
          </div>
        )}
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            paddingTop: "1rem",
            borderTop: "2px solid var(--color-border)",
            fontSize: "1.5rem",
            fontWeight: "bold",
          }}
        >
          <span style={{ color: "var(--color-text-primary)" }}>Total:</span>
          <span style={{ color: "var(--color-primary)" }}>
            ${total.toFixed(2)}
          </span>
        </div>
      </div>

      {/* Hidden Print Content */}
      <div style={{ display: "none" }}>
        <ReceiptPrintContent ref={printRef} openBill={openBill} />
      </div>
    </Modal>

    {/* Confirm + PIN gate before closing the bill (irreversible) */}
    <PinConfirmModal
      open={showPinConfirm}
      onClose={() => setShowPinConfirm(false)}
      onConfirm={handlePayment}
      expectedPin={ORDER_ACTION_PIN}
      isProcessing={isPaying}
      title="Confirmar pago"
      confirmLabel="Pagar y Cerrar"
      message={`Vas a cerrar la cuenta "${openBill.temporal_identifier}" por un total de $${total.toFixed(
        2,
      )}.${
        cashChange.kind === "change"
          ? ` Cambio: ${formatMoney(cashChange.amount)}.`
          : ""
      } Esta acción no se puede deshacer.`}
    />
    </>
  );
}
