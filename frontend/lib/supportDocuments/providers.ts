import type { Provider } from "../../types/support-document.ts";

export type ProviderSearchField = "id" | "name";

const NORMALIZE: Record<ProviderSearchField, (text: string) => string> = {
  id: (text) => text.replace(/[.\s-]/g, ""),
  name: (text) =>
    text
      .normalize("NFD")
      .replace(/[\u0300-\u036f]/g, "")
      .toLowerCase()
      .trim(),
};

export function filterProviders(
  providers: readonly Provider[],
  field: ProviderSearchField,
  text: string
): Provider[] {
  const normalize = NORMALIZE[field];
  const search = normalize(text);
  return providers.filter((provider) => normalize(provider[field]).includes(search));
}

/** `-1` means no option is highlighted. */
export function nextHighlight(
  current: number,
  key: "ArrowDown" | "ArrowUp",
  count: number
): number {
  if (count === 0) return -1;
  if (key === "ArrowDown") return (current + 1) % count;
  return current <= 0 ? count - 1 : current - 1;
}
