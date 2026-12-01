"use client";

import { formatCountdown, getCountdownColor } from "@/lib/kitchen/countdown";
import type { OffscreenSummary } from "@/lib/kitchen/offscreen";

interface OffscreenCommandsBarProps {
  summary: OffscreenSummary | null;
  onGo: (commandId: string) => void;
}

export default function OffscreenCommandsBar({ summary, onGo }: OffscreenCommandsBarProps) {
  if (summary === null) return null;

  const { count, target } = summary;
  const arrow = target.direction === "above" ? "↑" : "↓";
  const text = `${arrow} ${count} ${count === 1 ? "comanda" : "comandas"} fuera de pantalla · más urgente: ${target.temporal_identifier} ${formatCountdown(target.remainingMs)}`;
  const colors = getCountdownColor(target.remainingMs);

  return (
    <button
      type="button"
      aria-label={text}
      onClick={() => onGo(target.id)}
      style={{
        position: "fixed",
        left: 0,
        right: 0,
        bottom: 0,
        height: "56px",
        zIndex: 50,
        width: "100%",
        border: "none",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        gap: "0.75rem",
        fontSize: "1.1rem",
        fontWeight: "bold",
        cursor: "pointer",
        boxShadow: "var(--shadow-md)",
        backgroundColor: colors.bg,
        color: colors.text,
      }}
    >
      {text}
    </button>
  );
}
