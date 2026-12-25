// What the DNS dialog owns: the mode, which decides both whether the module
// runs and whether the system's queries are pointed at it, and the rules the
// module follows. The two are saved together but through two requests the
// service applies separately, so saveDnsSettings reports which of them
// reached the store instead of pretending the pair is one write.
import { putDnsRules, putSetting } from "@/api";
import { errorText } from "@/api/errors";
import type { DnsFallbackMode, DnsMode, DnsRule, Setting } from "@/api/types";

export const dnsModeItems = (t: (key: string) => string) => [
  { value: "off", title: t("dns.modeOff") },
  { value: "service", title: t("dns.modeService") },
  { value: "hijack", title: t("dns.modeHijack") },
];

/** what each mode means, shown under the choice */
export const dnsModeHelp = (t: (key: string) => string) => ({
  off: t("dns.modeOffHelp"),
  service: t("dns.modeServiceHelp"),
  hijack: t("dns.modeHijackHelp"),
});

export const dnsFallbackModeItems = (t: (key: string) => string) => [
  { value: "system+public", title: t("dns.fallbackSystemPublic") },
  { value: "system", title: t("dns.fallbackSystem") },
];

/** what each fallback mode does, shown under the choice */
export const dnsFallbackModeHelp = (t: (key: string) => string) => ({
  "system+public": t("dns.fallbackSystemPublicHelp"),
  system: t("dns.fallbackSystemHelp"),
});

/** the risks of both fallback modes, shown in the info tooltip */
export const dnsFallbackModeRisks = (t: (key: string) => string) => ({
  "system+public": t("dns.fallbackSystemPublicRisk"),
  system: t("dns.fallbackSystemRisk"),
});

/** The mode a service stores, mirroring configure.ResolveDnsMode: a mode it does
 *  not know is read as off rather than silently turning interception on, and a
 *  service that predates the mode answers through the opt-out it does have. */
export function resolveDnsMode(setting: Setting | undefined): DnsMode {
  const mode = setting?.dnsMode;
  if (mode === "off" || mode === "service" || mode === "hijack") return mode;
  if (mode) return "off";
  return setting?.dnsHijack === "no" ? "off" : "hijack";
}

/** The fallback mode a service stores, mirroring configure.ResolveDnsFallbackMode:
 *  a missing or empty value is the compatibility default, while a value this
 *  build does not know reads fail-closed as system-only so public DNS is not
 *  contacted by mistake. */
export function resolveDnsFallbackMode(
  setting: Setting | undefined,
): DnsFallbackMode {
  const mode = setting?.dnsFallbackMode;
  if (mode === "system" || mode === "system+public") return mode;
  if (mode) return "system";
  return "system+public";
}

export const defaultDnsRules: DnsRule[] = [
  { server: "localhost", domains: "geosite:private", outbound: "direct" },
  { server: "1.0.0.1", domains: "", outbound: "proxy" },
];

export const cloneDnsRules = (rules: DnsRule[]): DnsRule[] =>
  rules.map((rule) => ({ ...rule }));

/** The form shape. Fields set outside the dialog (the DNS module's matchers)
 *  survive a save; `upstream` and `domain` are the migrated aliases of the two
 *  edited fields and the generator prefers them, so they fold into the form and
 *  are not sent back. */
export function normalizeDnsRules(
  stored: Partial<DnsRule>[] | null | undefined,
): DnsRule[] {
  if (!stored?.length) return cloneDnsRules(defaultDnsRules);
  return stored.map(({ upstream, domain, ...rule }) => ({
    ...rule,
    server: (upstream as string) || rule.server || "",
    domains: (domain as string) || rule.domains || "",
    outbound: rule.outbound || "direct",
  }));
}

/** a rule without a server is a row the user has not filled in yet */
export const dnsRulesPayload = (rules: DnsRule[]): DnsRule[] =>
  rules.filter((rule) => rule.server.trim() !== "");

export type DnsSaveResult =
  /** the writes the dialog owed succeeded; the flags say which those were */
  | { status: "saved"; rules: boolean; mode: boolean; fallback: boolean }
  /** the rules are stored, the setting was refused: the retry owes only the
   *  setting fields the flags name */
  | {
      status: "partial";
      error: string;
      mode: boolean;
      fallback: boolean;
    }
  /** nothing was stored; the form stays as it was */
  | { status: "failed"; error: string };

/** The rules go first and the setting last: the write that makes DNS active
 *  is the one that must not be left standing over a rejected one. A service
 *  that refuses the setting has then already stored the rules, which the
 *  caller records so the retry does not send them again. Mode and fallback
 *  share one setting request, so an accepted write applies them together. */
export async function saveDnsSettings(input: {
  mode: DnsMode;
  storedMode: DnsMode;
  fallbackMode: DnsFallbackMode;
  storedFallbackMode: DnsFallbackMode;
  rules: DnsRule[];
  rulesDirty: boolean;
}): Promise<DnsSaveResult> {
  const {
    mode,
    storedMode,
    fallbackMode,
    storedFallbackMode,
    rules,
    rulesDirty,
  } = input;
  // An off mode keeps the rules: nothing would read them, and dropping them
  // would make turning the module back on a different configuration.
  const writeRules = mode !== "off" && rulesDirty;
  if (writeRules) {
    try {
      await putDnsRules(dnsRulesPayload(rules));
    } catch (err) {
      return { status: "failed", error: errorText(err) };
    }
  }
  const modeChanged = mode !== storedMode;
  const fallbackChanged = fallbackMode !== storedFallbackMode;
  if (modeChanged || fallbackChanged) {
    const setting: { dnsMode?: DnsMode; dnsFallbackMode?: DnsFallbackMode } =
      {};
    if (modeChanged) setting.dnsMode = mode;
    if (fallbackChanged) setting.dnsFallbackMode = fallbackMode;
    try {
      await putSetting(setting);
    } catch (err) {
      return writeRules
        ? {
            status: "partial",
            error: errorText(err),
            mode: modeChanged,
            fallback: fallbackChanged,
          }
        : { status: "failed", error: errorText(err) };
    }
  }
  return {
    status: "saved",
    rules: writeRules,
    mode: modeChanged,
    fallback: fallbackChanged,
  };
}
