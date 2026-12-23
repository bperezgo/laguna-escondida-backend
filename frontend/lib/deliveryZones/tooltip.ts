const ENTITIES: Record<string, string> = {
  "&": "&amp;",
  "<": "&lt;",
  ">": "&gt;",
  '"': "&quot;",
  "'": "&#39;",
};

/** Leaflet inserts string tooltips as HTML; zone names are typed by users. */
export function tooltipText(text: string): string {
  return text.replace(/[&<>"']/g, (char) => ENTITIES[char]);
}
