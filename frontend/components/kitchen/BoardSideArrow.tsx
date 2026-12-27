"use client";

import { formatCountdown, getCountdownColor } from "@/lib/kitchen/countdown";
import type { BoardSide } from "@/lib/kitchen/boardScroll";
import type { OffscreenSummary } from "@/lib/kitchen/offscreen";
import styles from "./KitchenBoard.module.css";

interface BoardSideArrowProps {
  side: BoardSide;
  summary: OffscreenSummary | null;
  onScroll: (side: BoardSide) => void;
}

export default function BoardSideArrow({ side, summary, onScroll }: BoardSideArrowProps) {
  if (summary === null) return null;

  const { count, target } = summary;
  const countdown = formatCountdown(target.remainingMs);
  const where = side === "left" ? "a la izquierda" : "a la derecha";
  const label = `Comandas ${where}: ${count} · más urgente: ${target.temporal_identifier} ${countdown}`;
  const colors = getCountdownColor(target.remainingMs);

  return (
    <button
      type="button"
      className={styles.arrow}
      aria-label={label}
      title={label}
      onClick={() => onScroll(side)}
      style={{
        color: colors.text,
        // The countdown backgrounds are translucent, so they sit over an opaque one.
        backgroundColor: "var(--color-surface)",
        backgroundImage: `linear-gradient(${colors.bg}, ${colors.bg})`,
      }}
    >
      <span className={styles.symbol}>{side === "left" ? "‹" : "›"}</span>
      <span>{count}</span>
      <span
        className={styles.countdown}
        // "-100:00" and beyond would spill out of the 48px button.
        style={countdown.length > 6 ? { fontSize: "0.65rem" } : undefined}
      >
        {countdown}
      </span>
    </button>
  );
}
