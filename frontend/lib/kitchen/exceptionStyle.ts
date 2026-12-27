export function choiceChip(choice: { slot_name: string; is_exception?: boolean }): {
  title: string;
  style: { backgroundColor: string; color: string; fontWeight: number };
} {
  if (choice.is_exception) {
    return {
      title: `Cambio en ${choice.slot_name}`,
      style: { backgroundColor: "var(--color-exception)", color: "#ffffff", fontWeight: 800 },
    };
  }
  return {
    title: choice.slot_name,
    style: {
      backgroundColor: "var(--color-neutral-bg)",
      color: "var(--color-neutral-text)",
      fontWeight: 600,
    },
  };
}

export const NOTE_STYLE = {
  color: "var(--color-exception-text)",
  backgroundColor: "var(--color-exception-light)",
  fontWeight: 800,
  fontSize: "1.25rem",
  borderLeft: "4px solid var(--color-exception)",
  padding: "0.35rem 0.6rem",
  borderRadius: "var(--radius-sm)",
  marginTop: "0.25rem",
  overflowWrap: "anywhere",
} as const;
