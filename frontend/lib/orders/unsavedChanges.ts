import type { OrderType } from "../../types/commandItem.ts";
import { identifierPrefix, type OrderContact } from "./orderTypePayload.ts";

export interface SignedLine {
  product: { id: string };
  quantity: number;
  notes: string;
  choices: string[];
}

// An order-independent fingerprint of the editable state, compared against the last saved one.
export function orderSignature(
  identifier: string,
  descriptor: string,
  lines: SignedLine[],
): string {
  const signed = lines
    .map((i) => {
      const ch = [...i.choices].sort().join(",");
      return `${i.product.id}|${i.quantity}|${i.notes.trim()}|${ch}`;
    })
    .sort()
    .join("§");
  return `${identifier.trim()}¦${(descriptor || "").trim()}¦${signed}`;
}

export type OrderExit = "close" | "pay" | "remove";

export function needsExitWarning(
  exit: OrderExit,
  hasUnsavedChanges: boolean,
): boolean {
  return exit !== "remove" && hasUnsavedChanges;
}

export function newOrderHasChanges(draft: {
  identifier: string;
  orderType: OrderType;
  descriptor: string;
  lineCount: number;
  contact: OrderContact;
}): boolean {
  const { contact } = draft;
  const identifier = draft.identifier.trim();
  return (
    draft.lineCount > 0 ||
    draft.descriptor.trim() !== "" ||
    contact.customerName.trim() !== "" ||
    contact.customerPhone.trim() !== "" ||
    contact.deliveryAddress.trim() !== "" ||
    contact.pin !== null ||
    (identifier !== "" && identifier !== identifierPrefix(draft.orderType))
  );
}

export type ExitWarning = "close-edit" | "pay-edit" | "close-create";

const EXIT_WARNING_COPY: Record<ExitWarning, { message: string; confirmLabel: string }> = {
  "close-edit": {
    message: "Tienes cambios sin guardar. ¿Seguro que quieres salir?",
    confirmLabel: "Salir sin guardar",
  },
  "pay-edit": {
    message:
      "Tienes cambios sin guardar que no se cobrarán. ¿Seguro que quieres continuar al pago?",
    confirmLabel: "Pagar sin guardar",
  },
  "close-create": {
    message: "No has guardado esta orden. ¿Seguro que quieres salir?",
    confirmLabel: "Salir sin guardar",
  },
};

export function exitWarningCopy(warning: ExitWarning): {
  message: string;
  confirmLabel: string;
} {
  return EXIT_WARNING_COPY[warning];
}
