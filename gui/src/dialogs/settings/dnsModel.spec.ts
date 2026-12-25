// @vitest-environment happy-dom
import { beforeEach, describe, expect, test, vi } from "vitest";
import type { Setting } from "@/api/types";

const api = vi.hoisted(() => ({ putDnsRules: vi.fn(), putSetting: vi.fn() }));
vi.mock("@/api", () => api);

import {
  resolveDnsFallbackMode,
  resolveDnsMode,
  saveDnsSettings,
} from "./dnsModel";

const setting = (fields: Partial<Setting>) => fields as Setting;

describe("the mode a service stores", () => {
  test("reads the mode it knows as it is", () => {
    for (const mode of ["off", "service", "hijack"] as const)
      expect(resolveDnsMode(setting({ dnsMode: mode }))).toBe(mode);
  });

  // a service that predates the mode carries the decision in the opt-out, and
  // anything but an explicit refusal there is the historical interception
  test("falls back to the opt-out when no mode is stored", () => {
    expect(resolveDnsMode(setting({ dnsHijack: "no" }))).toBe("off");
    expect(resolveDnsMode(setting({ dnsMode: "", dnsHijack: "no" }))).toBe(
      "off",
    );
    expect(resolveDnsMode(setting({ dnsHijack: "yes" }))).toBe("hijack");
    expect(resolveDnsMode(setting({ dnsHijack: "default" }))).toBe("hijack");
    expect(resolveDnsMode(setting({}))).toBe("hijack");
  });

  // an unrecognised value must never read as interception; configure.ResolveDnsMode
  // refuses one on a write and resolves one to off on a read
  test("reads a mode this build does not know as off", () => {
    expect(resolveDnsMode(setting({ dnsMode: "hijackk" as never }))).toBe(
      "off",
    );
  });
});

describe("the fallback mode a service stores", () => {
  test("reads the fallback mode it knows as it is", () => {
    for (const mode of ["system", "system+public"] as const)
      expect(resolveDnsFallbackMode(setting({ dnsFallbackMode: mode }))).toBe(
        mode,
      );
  });

  // missing or empty is the compatibility default, matching the backend
  test("defaults to system+public when no fallback mode is stored", () => {
    expect(resolveDnsFallbackMode(undefined)).toBe("system+public");
    expect(resolveDnsFallbackMode(setting({}))).toBe("system+public");
    expect(resolveDnsFallbackMode(setting({ dnsFallbackMode: "" }))).toBe(
      "system+public",
    );
  });

  // an unrecognised value must fail closed: configure.ResolveDnsFallbackMode
  // refuses one on a write and resolves one to system-only on a read
  test("reads a fallback mode this build does not know as system", () => {
    expect(
      resolveDnsFallbackMode(setting({ dnsFallbackMode: "public" as never })),
    ).toBe("system");
  });
});

describe("saving the DNS dialog", () => {
  const rules = [{ server: "1.1.1.1", domains: "", outbound: "direct" }];
  const base = {
    fallbackMode: "system+public" as const,
    storedFallbackMode: "system+public" as const,
  };

  beforeEach(() => {
    api.putDnsRules.mockReset().mockResolvedValue({});
    api.putSetting.mockReset().mockResolvedValue({});
  });

  test("writes only what changed", async () => {
    expect(
      await saveDnsSettings({
        ...base,
        mode: "hijack",
        storedMode: "hijack",
        rules,
        rulesDirty: false,
      }),
    ).toEqual({ status: "saved", rules: false, mode: false, fallback: false });
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).not.toHaveBeenCalled();
  });

  test("stores the rules before the mode that activates them", async () => {
    const order: string[] = [];
    api.putDnsRules.mockImplementation(async () => void order.push("rules"));
    api.putSetting.mockImplementation(async () => void order.push("setting"));
    expect(
      await saveDnsSettings({
        ...base,
        mode: "service",
        storedMode: "hijack",
        rules,
        rulesDirty: true,
      }),
    ).toEqual({ status: "saved", rules: true, mode: true, fallback: false });
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsMode: "service",
    });
    expect(order).toEqual(["rules", "setting"]);
  });

  // dropping them would make switching the mode back on a different
  // configuration, and nothing would have read them in the meantime
  test("keeps the rules an off mode puts out of reach", async () => {
    expect(
      await saveDnsSettings({
        ...base,
        mode: "off",
        storedMode: "hijack",
        rules,
        rulesDirty: true,
      }),
    ).toEqual({ status: "saved", rules: false, mode: true, fallback: false });
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({ dnsMode: "off" });
  });

  test("writes only the fallback mode when only it changed", async () => {
    expect(
      await saveDnsSettings({
        mode: "hijack",
        storedMode: "hijack",
        fallbackMode: "system",
        storedFallbackMode: "system+public",
        rules,
        rulesDirty: false,
      }),
    ).toEqual({ status: "saved", rules: false, mode: false, fallback: true });
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsFallbackMode: "system",
    });
  });

  test("writes mode and fallback in one setting request after the rules", async () => {
    const order: string[] = [];
    api.putDnsRules.mockImplementation(async () => void order.push("rules"));
    api.putSetting.mockImplementation(async () => void order.push("setting"));
    expect(
      await saveDnsSettings({
        mode: "service",
        storedMode: "hijack",
        fallbackMode: "system",
        storedFallbackMode: "system+public",
        rules,
        rulesDirty: true,
      }),
    ).toEqual({ status: "saved", rules: true, mode: true, fallback: true });
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsMode: "service",
      dnsFallbackMode: "system",
    });
    expect(order).toEqual(["rules", "setting"]);
  });

  test("still writes the fallback mode when the mode is off", async () => {
    expect(
      await saveDnsSettings({
        mode: "off",
        storedMode: "off",
        fallbackMode: "system",
        storedFallbackMode: "system+public",
        rules,
        rulesDirty: true,
      }),
    ).toEqual({ status: "saved", rules: false, mode: false, fallback: true });
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsFallbackMode: "system",
    });
  });

  test("stores nothing and keeps the form as it was when the rules are refused", async () => {
    api.putDnsRules.mockRejectedValueOnce(new Error("bad upstream"));
    const result = await saveDnsSettings({
      ...base,
      mode: "service",
      storedMode: "hijack",
      rules,
      rulesDirty: true,
    });
    expect(result.status).toBe("failed");
    expect(api.putSetting).not.toHaveBeenCalled();
  });

  test("reports the half that landed so the retry owes only the mode", async () => {
    api.putSetting.mockRejectedValueOnce(new Error("mode refused"));
    const result = await saveDnsSettings({
      ...base,
      mode: "service",
      storedMode: "hijack",
      rules,
      rulesDirty: true,
    });
    expect(result).toEqual({
      status: "partial",
      error: "mode refused",
      mode: true,
      fallback: false,
    });
  });

  test("reports the half that landed so the retry owes only the fallback", async () => {
    api.putSetting.mockRejectedValueOnce(new Error("fallback refused"));
    const result = await saveDnsSettings({
      mode: "hijack",
      storedMode: "hijack",
      fallbackMode: "system",
      storedFallbackMode: "system+public",
      rules,
      rulesDirty: true,
    });
    expect(result).toEqual({
      status: "partial",
      error: "fallback refused",
      mode: false,
      fallback: true,
    });
  });

  test("reports a refused combined setting write with both fields named", async () => {
    api.putSetting.mockRejectedValueOnce(new Error("settings refused"));
    const result = await saveDnsSettings({
      mode: "service",
      storedMode: "hijack",
      fallbackMode: "system",
      storedFallbackMode: "system+public",
      rules,
      rulesDirty: true,
    });
    expect(result).toEqual({
      status: "partial",
      error: "settings refused",
      mode: true,
      fallback: true,
    });
  });

  test("reports a refused mode on its own as nothing stored", async () => {
    api.putSetting.mockRejectedValueOnce(new Error("mode refused"));
    expect(
      await saveDnsSettings({
        ...base,
        mode: "off",
        storedMode: "hijack",
        rules,
        rulesDirty: false,
      }),
    ).toEqual({ status: "failed", error: "mode refused" });
  });

  test("reports a refused fallback on its own as nothing stored", async () => {
    api.putSetting.mockRejectedValueOnce(new Error("fallback refused"));
    expect(
      await saveDnsSettings({
        mode: "hijack",
        storedMode: "hijack",
        fallbackMode: "system",
        storedFallbackMode: "system+public",
        rules,
        rulesDirty: false,
      }),
    ).toEqual({ status: "failed", error: "fallback refused" });
  });
});
