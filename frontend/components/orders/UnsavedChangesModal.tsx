"use client";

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
          <Button type="button" variant="secondary" onClick={onKeepEditing}>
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
