import type { GeoKind, GeoSelection, GeoSelectionItem } from "@/api/types";
import { splitOutside } from "./rules";

export type { GeoKind, GeoSelection, GeoSelectionItem };

export function normalizeAttrs(attrs: string[] = []): string[] {
  return [
    ...new Set(attrs.map((attr) => attr.trim().toLowerCase()).filter(Boolean)),
  ].sort();
}

// geoExpression builds the RoutingA argument for a picked category.
// Tags become lowercase for readability; attributes are case-insensitive,
// sorted and joined with @ because RoutingA arguments split on commas.
export function geoExpression(
  file: string,
  kind: GeoKind,
  tag: string,
  attrs: string[] = [],
): string {
  const name = tag.trim().toLowerCase();
  const list = normalizeAttrs(attrs);
  const suffix = kind === "site" && list.length ? `@${list.join("@")}` : "";
  if (file === "geosite.dat") return `geosite:${name}${suffix}`;
  if (file === "geoip.dat") return `geoip:${name}`;
  return `ext:"${file}:${name}${suffix}"`;
}

// appendArgument adds one argument to a condition's comma-separated list,
// keeping existing quotes and parentheses intact; null means the current
// text is not a valid argument list and should not be rewritten.
export function appendArgument(value: string, argument: string): string | null {
  const existing = value.trim();
  const next = argument.trim();
  if (!next) return null;
  if (!existing) return next;
  const parts = splitOutside(existing, ",");
  if (!parts || parts.some((part) => !part)) return null;
  return [...parts, next].join(", ");
}

// appendArguments adds every argument in order, refusing the whole list when
// any step would rewrite a malformed condition.
export function appendArguments(value: string, args: string[]): string | null {
  let next = value;
  for (const arg of args) {
    const appended = appendArgument(next, arg);
    if (appended === null) return null;
    next = appended;
  }
  return next;
}

export function selectionExpressions(selection: GeoSelection): string[] {
  return selection.selections?.length
    ? selection.selections.map((item) => item.expression)
    : [selection.expression];
}
