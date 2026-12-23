import type { GeoKind, GeoSelection } from "@/api/types";
import { splitOutside } from "./rules";

export type { GeoKind, GeoSelection };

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
  const list = [
    ...new Set(attrs.map((attr) => attr.trim().toLowerCase()).filter(Boolean)),
  ].sort();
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
