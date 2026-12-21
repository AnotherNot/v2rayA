// The proxy group name rule shared by the new-group prompt and RoutingA:
// ASCII letters, digits and underscores, starting with a letter, at most
// 10 characters; proxy, direct and block are reserved in any case.
export const OUTBOUND_NAME_MAX_LENGTH = 10;
export const OUTBOUND_NAME_PATTERN = /^[A-Za-z][A-Za-z0-9_]*$/;
const RESERVED_OUTBOUND_NAMES = ["proxy", "direct", "block"];

export function isValidOutboundName(name: string): boolean {
  return (
    name.length <= OUTBOUND_NAME_MAX_LENGTH && OUTBOUND_NAME_PATTERN.test(name)
  );
}

export function isReservedOutboundName(name: string): boolean {
  return RESERVED_OUTBOUND_NAMES.includes(name.toLowerCase());
}
