import { featureVisible } from "../plans.ts";

// featureVisible answers true on the edge, so the edge check is separate.
export function showAgentAvailability(isEdge: boolean, plan: string | null | undefined): boolean {
  return !isEdge && featureVisible("agents", plan, false);
}

export function initialAgentAvailability(product?: { available_to_agent?: boolean } | null): boolean {
  return product ? product.available_to_agent !== false : true;
}

export function withAgentAvailability<T extends object>(
  data: T,
  show: boolean,
  value: boolean,
): T & { available_to_agent?: boolean } {
  return show ? { ...data, available_to_agent: value } : data;
}
