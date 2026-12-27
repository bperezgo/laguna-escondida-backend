"use client";

import { useEffect, useRef } from "react";
import { Button, Modal } from "@/components/ui";

export interface UnsavedChangesModalProps {
  open: boolean;
  message: string;
  confirmLabel: string;
  onKeepEditing: () => void;
  onDiscard: () => void;
}

export default function UnsavedChangesModal({
  open,
  message,
  confirmLabel,
  onKeepEditing,
  onDiscard,
}: UnsavedChangesModalProps) {
  const keepEditingRef = useRef<HTMLButtonElement>(null);

  // Tab stays inside the warning: behind it, Enter would act on the orders page.
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Tab") return;
      const dialog = keepEditingRef.current?.closest('[role="dialog"]');
      if (!dialog) return;
      e.preventDefault();
      const buttons = Array.from(dialog.querySelectorAll("button"));
      const current = buttons.findIndex((b) => b === document.activeElement);
      const next = e.shiftKey
        ? current <= 0 ? buttons.length - 1 : current - 1
        : (current + 1) % buttons.length;
      buttons[next].focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <Modal
      open={open}
      onClose={onKeepEditing}
      title="Cambios sin guardar"
      size="sm"
      // The order form underneath already holds the body scroll lock.
      lockScroll={false}
      footer={
        <>
          {/* Takes focus from the form underneath, where Enter would still save the order. */}
          <Button
            ref={keepEditingRef}
            type="button"
            variant="secondary"
            autoFocus
            onClick={onKeepEditing}
          >
            Seguir editando
          </Button>
          <Button type="button" variant="danger" onClick={onDiscard}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <p
        style={{
          margin: 0,
          color: "var(--color-text-secondary)",
          fontSize: "1rem",
        }}
      >
        {message}
      </p>
    </Modal>
  );
}
