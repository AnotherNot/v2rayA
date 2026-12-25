// @vitest-environment happy-dom
import {
  afterAll,
  afterEach,
  beforeEach,
  describe,
  expect,
  test,
  vi,
} from "vitest";
import {
  enableAutoUnmount,
  flushPromises,
  type VueWrapper,
} from "@vue/test-utils";
import { mountWithApp } from "@/test/mount";
import { closeAllDialogs } from "@/composables/useDialog";
import { closeAllNotices, noticeState } from "@/composables/useNotify";
import DialogHost from "@/components/hosts/DialogHost.vue";
import en from "@/locales/en";
import type { GeoSelection, Setting } from "@/api/types";

const api = vi.hoisted(() => ({
  getDnsRules: vi.fn(),
  getOutbounds: vi.fn(),
  getSetting: vi.fn(),
  putDnsRules: vi.fn(),
  putSetting: vi.fn(),
  getDnsSource: vi.fn(),
  putDnsSource: vi.fn(),
  deleteDnsSource: vi.fn(),
  getGeoAssets: vi.fn(),
  getGeoTags: vi.fn(),
  getGeoTag: vi.fn(),
  getGeoDomains: vi.fn(),
}));
vi.mock("@/api", () => api);

import Dns from "./Dns.vue";
import GeoPicker from "./routingA/GeoPicker.vue";
import RuleSource from "./RuleSource.vue";

enableAutoUnmount(afterEach);
afterEach(() => {
  closeAllDialogs();
});
afterAll(() => vi.unstubAllGlobals());

function button(w: VueWrapper, text: string) {
  return w.findAll("button").find((b) => b.text() === text)!;
}

// The rule source panel is a text field too, and it sits above the rules, so
// the rule fields are what is left once the panel's own subtree is dropped.
function outsidePanel<T extends HTMLElement>(w: VueWrapper, selector: string) {
  const panel = w.findComponent(RuleSource);
  return w
    .findAll<T>(selector)
    .filter((el) => !panel.element.contains(el.element));
}

function servers(w: VueWrapper) {
  return outsidePanel<HTMLInputElement>(
    w,
    ".v-text-field:not(.v-select) input",
  );
}

function domains(w: VueWrapper) {
  return w.findAll<HTMLTextAreaElement>('textarea:not([aria-hidden="true"])');
}

function pickerButtons(w: VueWrapper) {
  return w.findAll('[data-testid="dns-geo-picker"]');
}

async function settle() {
  await flushPromises();
  await flushPromises();
}

async function openGeoPicker(w: VueWrapper, host: VueWrapper, index = 0) {
  await pickerButtons(w)[index].trigger("click");
  await settle();
  return host.getComponent(GeoPicker);
}

/** the rule editor's outbounds follow the mode and fallback selects */
function outbounds(w: VueWrapper) {
  return w.findAllComponents({ name: "VSelect" }).slice(2);
}

function fallbackSelect(w: VueWrapper) {
  return w.findAllComponents({ name: "VSelect" })[1];
}

async function chooseMode(w: VueWrapper, title: string) {
  await w
    .findAllComponents({ name: "VSelect" })[0]
    .vm.$emit(
      "update:modelValue",
      title === en.dns.modeOff
        ? "off"
        : title === en.dns.modeService
          ? "service"
          : "hijack",
    );
  await flushPromises();
}

async function chooseFallback(
  w: VueWrapper,
  value: "system" | "system+public",
) {
  await fallbackSelect(w).vm.$emit("update:modelValue", value);
  await flushPromises();
}

const stored = [
  {
    server: "https://dns.example/dns-query",
    domains: "geosite:cn\ndomain:example.com",
    outbound: "regional",
  },
  { server: "9.9.9.9", domains: "", outbound: "direct" },
];

const setting = (
  dnsMode: Setting["dnsMode"],
  dnsFallbackMode?: Setting["dnsFallbackMode"],
): { setting: Setting } => ({
  setting: {
    transparent: "proxy",
    dnsMode,
    ...(dnsFallbackMode === undefined ? {} : { dnsFallbackMode }),
  } as Setting,
});

describe("the DNS settings dialog", () => {
  beforeEach(() => {
    // Happy DOM omits the optional viewport API used by Vuetify's menus.
    vi.stubGlobal("visualViewport", undefined);
    closeAllNotices();
    api.getDnsRules.mockReset().mockResolvedValue({ rules: stored });
    api.getOutbounds
      .mockReset()
      .mockResolvedValue({ outbounds: ["proxy", "regional"] });
    api.getSetting.mockReset().mockResolvedValue(setting("hijack"));
    api.putDnsRules.mockReset().mockResolvedValue({});
    api.putSetting.mockReset().mockResolvedValue({});
    // no source is configured, so the panel shows its empty form
    api.getDnsSource.mockReset().mockResolvedValue({
      url: "",
      version: "",
      remarks: "",
    });
    api.putDnsSource.mockReset().mockResolvedValue({
      url: "",
      version: "",
      alreadyUpToDate: false,
    });
    api.deleteDnsSource.mockReset().mockResolvedValue({});
    api.getGeoAssets.mockReset().mockResolvedValue({
      assets: [
        {
          name: "geosite.dat",
          kind: "site",
          available: true,
          size: 2294341,
          mtime: "2026-09-28T20:34:24Z",
          tags: 1542,
          entries: 109702,
        },
        {
          name: "LoyalsoldierSite.dat",
          kind: "site",
          available: true,
          size: 11808089,
          mtime: "2026-12-15T22:04:00Z",
          tags: 1568,
          entries: 544337,
        },
        {
          name: "geoip.dat",
          kind: "ip",
          available: true,
          size: 23330258,
          mtime: "2026-09-28T20:34:23Z",
          tags: 253,
          entries: 1381586,
        },
      ],
    });
    api.getGeoTags.mockReset().mockResolvedValue({
      file: "geosite.dat",
      kind: "site",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "GOOGLE", count: 964, attrs: ["cn"] }],
    });
    api.getGeoTag.mockReset().mockResolvedValue({
      file: "geosite.dat",
      kind: "site",
      tag: "GOOGLE",
      count: 964,
      filteredCount: 964,
      attrs: { cn: 126 },
      offset: 0,
      limit: 50,
      entries: [{ value: "www.example.com", type: "domain", attrs: ["cn"] }],
    });
    api.getGeoDomains.mockReset().mockResolvedValue({
      file: "geosite.dat",
      kind: "site",
      q: "",
      total: 0,
      offset: 0,
      limit: 50,
      matches: [],
    });
  });

  test("loads the fields and outbound choices, then saves the legacy array body", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(api.getDnsRules).toHaveBeenCalledOnce();
    expect(api.getOutbounds).toHaveBeenCalledOnce();
    expect(servers(w).map((input) => input.element.value)).toEqual(
      stored.map((r) => r.server),
    );
    expect(
      w
        .findAll<HTMLTextAreaElement>('textarea:not([aria-hidden="true"])')
        .map((input) => input.element.value),
    ).toEqual(stored.map((r) => r.domains));
    const selects = outbounds(w);
    expect(selects.map((select) => select.props("modelValue"))).toEqual([
      "regional",
      "direct",
    ]);
    await selects[0].find(".v-field").trigger("mousedown");
    await flushPromises();
    expect(
      Array.from(document.querySelectorAll('[role="option"]')).map((option) =>
        option.textContent?.trim(),
      ),
    ).toEqual(["direct", "proxy", "regional"]);
    await servers(w)[0].setValue("1.1.1.1");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledExactlyOnceWith([
      { ...stored[0], server: "1.1.1.1" },
      stored[1],
    ]);
    expect(api.putSetting).not.toHaveBeenCalled();
    expect(w.emitted("close")).toEqual([[]]);
  });

  test("opens on the stored mode and sends it as the only field when it changes", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(
      w.findAllComponents({ name: "VSelect" })[0].props("modelValue"),
    ).toBe("hijack");
    expect(fallbackSelect(w).props("modelValue")).toBe("system+public");
    expect(w.text()).toContain(en.dns.modeHijackHelp);
    await chooseMode(w, en.dns.modeService);
    expect(w.text()).toContain(en.dns.modeServiceHelp);
    await w.get("form").trigger("submit");
    await flushPromises();
    // the rules did not change, so the dialog owes the service the mode alone
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsMode: "service",
    });
    expect(w.emitted("close")).toEqual([[]]);
  });

  test("reads a mode a service that predates it answers through the opt-out", async () => {
    api.getSetting.mockResolvedValue({
      setting: { transparent: "proxy", dnsHijack: "no" } as Setting,
    });
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(
      w.findAllComponents({ name: "VSelect" })[0].props("modelValue"),
    ).toBe("off");
    expect(fallbackSelect(w).props("modelValue")).toBe("system+public");
  });

  test("reads valid fallback modes and resolves missing or unknown ones", async () => {
    api.getSetting.mockResolvedValueOnce(setting("hijack", "system"));
    let w = mountWithApp(Dns);
    await flushPromises();
    expect(fallbackSelect(w).props("modelValue")).toBe("system");
    expect(w.get('[data-testid="dns-fallback-help"]').text()).toContain(
      en.dns.fallbackSystemHelp,
    );

    api.getSetting.mockResolvedValueOnce(setting("hijack"));
    w = mountWithApp(Dns);
    await flushPromises();
    expect(fallbackSelect(w).props("modelValue")).toBe("system+public");

    api.getSetting.mockResolvedValueOnce(setting("hijack", "public"));
    w = mountWithApp(Dns);
    await flushPromises();
    expect(fallbackSelect(w).props("modelValue")).toBe("system");
  });

  test("changing the fallback mode marks the dialog dirty and saves only that key", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(button(w, en.operations.save).attributes("disabled")).toBeDefined();
    expect(w.get('[data-testid="dns-fallback-help"]').text()).toContain(
      en.dns.fallbackSystemPublicHelp,
    );
    await chooseFallback(w, "system");
    expect(w.get('[data-testid="dns-fallback-help"]').text()).toContain(
      en.dns.fallbackSystemHelp,
    );
    expect(
      button(w, en.operations.save).attributes("disabled"),
    ).toBeUndefined();
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsFallbackMode: "system",
    });
    expect(w.emitted("close")).toEqual([[]]);
  });

  test("saves mode and fallback in one request after the rules", async () => {
    const order: string[] = [];
    api.putDnsRules.mockImplementation(async () => void order.push("rules"));
    api.putSetting.mockImplementation(async () => void order.push("setting"));
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue("1.1.1.1");
    await chooseMode(w, en.dns.modeService);
    await chooseFallback(w, "system");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsMode: "service",
      dnsFallbackMode: "system",
    });
    expect(order).toEqual(["rules", "setting"]);
  });

  test("names a refused fallback and restores it after the rules were stored", async () => {
    api.getSetting.mockResolvedValue(setting("hijack", "system"));
    api.putSetting.mockRejectedValueOnce(new Error("fallback refused"));
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(fallbackSelect(w).props("modelValue")).toBe("system");
    await servers(w)[0].setValue("1.1.1.1");
    await chooseFallback(w, "system+public");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledOnce();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({
      dnsFallbackMode: "system+public",
    });
    expect(noticeState.current?.kind).toBe("warning");
    expect(noticeState.current?.text).toContain("fallback refused");
    expect(noticeState.current?.text).toContain(
      en.dns.fallbackSaveFailed.split("{message}")[0],
    );
    expect(fallbackSelect(w).props("modelValue")).toBe("system");
    await chooseFallback(w, "system+public");
    await w.get("form").trigger("submit");
    await flushPromises();
    // the rules are no longer owed, so only the setting is retried
    expect(api.putDnsRules).toHaveBeenCalledOnce();
    expect(api.putSetting).toHaveBeenCalledTimes(2);
  });

  test("names a refused combined setting change and restores both stored values", async () => {
    api.putSetting.mockRejectedValueOnce(new Error("settings refused"));
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue("1.1.1.1");
    await chooseMode(w, en.dns.modeService);
    await chooseFallback(w, "system");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(noticeState.current?.text).toContain("settings refused");
    expect(noticeState.current?.text).toContain(
      en.dns.settingsSaveFailed.split("{message}")[0],
    );
    expect(
      w.findAllComponents({ name: "VSelect" })[0].props("modelValue"),
    ).toBe("hijack");
    expect(fallbackSelect(w).props("modelValue")).toBe("system+public");
  });

  test("shows visible fallback help, the default-rule note and both risks in the tooltip", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    const info = w.get('[data-testid="dns-fallback-info"]');
    expect(info.attributes("aria-label")).toBe(en.dns.fallbackInfoLabel);
    expect(w.get('[data-testid="dns-fallback-help"]').text()).toContain(
      en.dns.fallbackSystemPublicHelp,
    );
    expect(w.get('[data-testid="dns-fallback-rule-note"]').text()).toContain(
      en.dns.fallbackRuleNote,
    );
    await info.trigger("mouseenter");
    await flushPromises();
    expect(document.body.textContent).toContain(
      en.dns.fallbackSystemPublicRisk,
    );
    expect(document.body.textContent).toContain(en.dns.fallbackSystemRisk);
  });

  test("keeps an untouched configuration out of the service entirely", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(button(w, en.operations.save).attributes("disabled")).toBeDefined();
    await button(w, en.operations.save).trigger("click");
    await flushPromises();
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).not.toHaveBeenCalled();
    expect(w.emitted("close")).toBeUndefined();
  });

  test("hides the rules when the mode is off and keeps the stored ones", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    await chooseMode(w, en.dns.modeOff);
    expect(w.text()).toContain(
      en.dns.offKeepsRules.replace("{n}", String(stored.length)),
    );
    expect(fallbackSelect(w).exists()).toBe(true);
    expect(servers(w)).toHaveLength(0);
    expect(w.text()).not.toContain(en.dns.addRule);
    await w.get("form").trigger("submit");
    await flushPromises();
    // nothing would read the rules, so dropping them would lose the
    // configuration the mode comes back to
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({ dnsMode: "off" });
    api.getSetting.mockResolvedValue(setting("off"));
    const reopened = mountWithApp(Dns);
    await flushPromises();
    expect(reopened.text()).toContain(
      en.dns.offKeepsRules.replace("{n}", String(stored.length)),
    );
    await chooseMode(reopened, en.dns.modeHijack);
    expect(servers(reopened).map((input) => input.element.value)).toEqual(
      stored.map((r) => r.server),
    );
  });

  test("does not send rules edits that an off mode has put out of reach", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue("1.1.1.1");
    await chooseMode(w, en.dns.modeOff);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).toHaveBeenCalledExactlyOnceWith({ dnsMode: "off" });
  });

  test("names the refusal when the mode follows rules the service has stored", async () => {
    api.putSetting.mockRejectedValue(new Error("mode refused"));
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue("192.0.2.53");
    await chooseMode(w, en.dns.modeService);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledOnce();
    expect(noticeState.current?.kind).toBe("warning");
    expect(noticeState.current?.text).toContain("mode refused");
    expect(noticeState.current?.text).toContain(
      en.dns.modeSaveFailed.split("{message}")[0],
    );
    expect(w.emitted("close")).toBeUndefined();
    // the choice returns to the mode that is in force, and the stored rules
    // are no longer owed
    expect(
      w.findAllComponents({ name: "VSelect" })[0].props("modelValue"),
    ).toBe("hijack");
    await chooseMode(w, en.dns.modeService);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledOnce();
    expect(api.putSetting).toHaveBeenCalledTimes(2);
  });

  test("keeps edits after a failed save and allows another attempt", async () => {
    api.putDnsRules.mockRejectedValueOnce(new Error("DNS rejected"));
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue("192.0.2.53");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.emitted("close")).toBeUndefined();
    expect(noticeState.current?.text).toContain("DNS rejected");
    expect(servers(w)[0].element.value).toBe("192.0.2.53");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenLastCalledWith([
      { ...stored[0], server: "192.0.2.53" },
      stored[1],
    ]);
    expect(w.emitted("close")).toEqual([[]]);
  });

  test("saves edits in order, omits blank servers and preserves nonblank whitespace", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue(" 1.1.1.1 ");
    await w
      .findAll('textarea:not([aria-hidden="true"])')[0]
      .setValue("geosite:private\nexample.org");
    outbounds(w)[0].vm.$emit("update:modelValue", "proxy");
    await button(w, en.dns.addRule).trigger("click");
    await servers(w)[2].setValue("   ");
    await w.findAll('button[aria-label="Delete"]')[1].trigger("click");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledExactlyOnceWith([
      {
        server: " 1.1.1.1 ",
        domains: "geosite:private\nexample.org",
        outbound: "proxy",
      },
    ]);
  });

  test("uses and restores the two neutral defaults when no rules are stored", async () => {
    api.getDnsRules.mockResolvedValue({ rules: [] });
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(servers(w).map((input) => input.element.value)).toEqual([
      "localhost",
      "1.0.0.1",
    ]);
  });

  test("restores the defaults over the stored rules", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue("changed");
    await w.findAll('button[aria-label="Delete"]')[1].trigger("click");
    await button(w, en.dns.resetDefault).trigger("click");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledExactlyOnceWith([
      { server: "localhost", domains: "geosite:private", outbound: "direct" },
      { server: "1.0.0.1", domains: "", outbound: "proxy" },
    ]);
  });

  test("normalizes missing fields and refuses to save without a DNS server", async () => {
    api.getDnsRules.mockResolvedValue({ rules: [{}] });
    const w = mountWithApp(Dns);
    await flushPromises();
    await servers(w)[0].setValue(" \t ");
    await w.get("form").trigger("submit");
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(noticeState.current?.kind).toBe("warning");
    expect(w.emitted("close")).toBeUndefined();
    await servers(w)[0].setValue("localhost");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(api.putDnsRules).toHaveBeenCalledExactlyOnceWith([
      { server: "localhost", domains: "", outbound: "direct" },
    ]);
  });

  test("does not overwrite settings after a failed load and cancel sends nothing", async () => {
    api.getDnsRules.mockRejectedValueOnce(new Error("DNS unavailable"));
    const w = mountWithApp(Dns);
    await flushPromises();
    expect(w.get(".v-alert").text()).toContain("DNS unavailable");
    expect(button(w, en.operations.save).attributes("disabled")).toBeDefined();
    await w.get("form").trigger("submit");
    await button(w, en.operations.cancel).trigger("click");
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).not.toHaveBeenCalled();
    expect(w.emitted("close")).toEqual([[]]);
  });

  test("cancel discards a chosen mode as well as the edits", async () => {
    const w = mountWithApp(Dns);
    await flushPromises();
    await chooseMode(w, en.dns.modeService);
    await servers(w)[0].setValue("192.0.2.53");
    await button(w, en.operations.cancel).trigger("click");
    await flushPromises();
    expect(api.putDnsRules).not.toHaveBeenCalled();
    expect(api.putSetting).not.toHaveBeenCalled();
    expect(w.emitted("close")).toEqual([[]]);
  });

  test("opens the site picker for a rule and appends the picked tag to that rule only", async () => {
    const w = mountWithApp(Dns);
    const host = mountWithApp(DialogHost);
    await settle();
    const picker = await openGeoPicker(w, host, 0);
    expect(picker.props("kind")).toBe("site");
    expect(picker.props("allowedFiles")).toEqual(["geosite.dat"]);
    expect(picker.props("allowAttrs")).toBe(false);
    expect(api.getGeoAssets).toHaveBeenCalledOnce();
    expect(api.getGeoTags).toHaveBeenCalledWith(
      expect.objectContaining({ file: "geosite.dat" }),
    );
    expect(picker.text()).not.toContain(en.routingA.geoPicker.ip);
    expect(picker.text()).not.toContain("LoyalsoldierSite.dat");
    expect(
      picker.get('[data-testid="geo-insert"]').attributes("disabled"),
    ).toBeDefined();

    await picker.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    await picker.get('[data-testid="geo-insert"]').trigger("click");
    await settle();

    expect(domains(w).map((input) => input.element.value)).toEqual([
      "geosite:cn\ndomain:example.com\ngeosite:google",
      "",
    ]);
    expect(host.findComponent(GeoPicker).exists()).toBe(false);
  });

  test("appends cleanly to existing lines and inserts into an empty rule without touching others", async () => {
    api.getDnsRules.mockResolvedValue({
      rules: [
        {
          server: "https://dns.example/dns-query",
          domains: "geosite:cn\n",
          outbound: "regional",
        },
        { server: "192.0.2.1", domains: "", outbound: "direct" },
        {
          server: "198.51.100.1",
          domains: "domain:example.com",
          outbound: "proxy",
        },
      ],
    });
    const w = mountWithApp(Dns);
    const host = mountWithApp(DialogHost);
    await settle();

    let picker = await openGeoPicker(w, host, 0);
    await picker.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    await picker.get('[data-testid="geo-insert"]').trigger("click");
    await settle();
    expect(domains(w).map((input) => input.element.value)).toEqual([
      "geosite:cn\ngeosite:google",
      "",
      "domain:example.com",
    ]);

    picker = await openGeoPicker(w, host, 1);
    await picker.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    await picker.get('[data-testid="geo-insert"]').trigger("click");
    await settle();
    expect(domains(w).map((input) => input.element.value)).toEqual([
      "geosite:cn\ngeosite:google",
      "geosite:google",
      "domain:example.com",
    ]);
  });

  test("closes the picker without a selection as a no-op", async () => {
    const w = mountWithApp(Dns);
    const host = mountWithApp(DialogHost);
    await settle();
    const before = domains(w).map((input) => input.element.value);

    let picker = await openGeoPicker(w, host, 0);
    expect(
      picker.get('[data-testid="geo-insert"]').attributes("disabled"),
    ).toBeDefined();
    await picker.get('[data-testid="geo-cancel"]').trigger("click");
    await settle();
    expect(host.findComponent(GeoPicker).exists()).toBe(false);
    expect(domains(w).map((input) => input.element.value)).toEqual(before);

    picker = await openGeoPicker(w, host, 0);
    await picker.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    await picker.get('[data-testid="geo-cancel"]').trigger("click");
    await settle();
    expect(domains(w).map((input) => input.element.value)).toEqual(before);
    expect(w.emitted("close")).toBeUndefined();
  });

  test("disables the rule picker while saving", async () => {
    let finish!: (value: unknown) => void;
    api.putDnsRules.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const w = mountWithApp(Dns);
    await settle();
    await servers(w)[0].setValue("192.0.2.1");
    await w.get("form").trigger("submit");
    await Promise.resolve();
    for (const action of pickerButtons(w))
      expect(action.attributes("disabled")).toBeDefined();
    finish({});
    await settle();
    for (const action of pickerButtons(w))
      expect(action.attributes("disabled")).toBeUndefined();
  });

  test("shows the picker's unavailable state when geosite.dat cannot be read", async () => {
    api.getGeoAssets.mockResolvedValue({
      assets: [
        {
          name: "geosite.dat",
          kind: "site",
          available: false,
          errorCode: "GEO_ASSET_MISSING",
        },
        {
          name: "LoyalsoldierSite.dat",
          kind: "site",
          available: false,
          errorCode: "GEO_ASSET_MISSING",
        },
        {
          name: "geoip.dat",
          kind: "ip",
          available: false,
          errorCode: "GEO_ASSET_MISSING",
        },
      ],
    });
    const w = mountWithApp(Dns);
    const host = mountWithApp(DialogHost);
    await settle();
    const picker = await openGeoPicker(w, host, 0);
    expect(picker.get('[data-testid="geo-asset-error"]').text()).toContain(
      "geosite.dat",
    );
    expect(
      picker.get('[data-testid="geo-insert"]').attributes("disabled"),
    ).toBeDefined();
    expect(
      picker.get('[data-testid="geo-search"] input').attributes("disabled"),
    ).toBeDefined();
    expect(api.getGeoTags).not.toHaveBeenCalled();
  });

  test("rejects picker results the DNS backend cannot expand", async () => {
    const w = mountWithApp(Dns);
    const host = mountWithApp(DialogHost);
    await settle();
    const original = stored[0].domains;
    const rejected: GeoSelection[] = [
      {
        kind: "site",
        file: "LoyalsoldierSite.dat",
        tag: "GFW",
        attrs: [],
        expression: 'ext:"LoyalsoldierSite.dat:gfw"',
      },
      {
        kind: "site",
        file: "LoyalsoldierSite.dat",
        tag: "GFW",
        attrs: [],
        expression: "geosite:gfw",
      },
      {
        kind: "site",
        file: "geosite.dat",
        tag: "GOOGLE",
        attrs: ["cn"],
        expression: "geosite:google@cn",
      },
      {
        kind: "ip",
        file: "geoip.dat",
        tag: "PRIVATE",
        attrs: [],
        expression: "geoip:private",
      },
      {
        kind: "site",
        file: "geosite.dat",
        tag: "GOOGLE",
        attrs: [],
        expression: "geosite:google\ninjected",
      },
    ];
    for (const selection of rejected) {
      closeAllNotices();
      const picker = await openGeoPicker(w, host, 0);
      picker.vm.$emit("close", selection);
      await settle();
      expect(domains(w)[0].element.value).toBe(original);
      expect(domains(w)[1].element.value).toBe(stored[1].domains);
      expect(noticeState.current?.kind).toBe("warning");
      expect(noticeState.current?.text).toBe(en.dns.geoUnsupported);
      expect(host.findComponent(GeoPicker).exists()).toBe(false);
    }
  });

  test("an import shows the rules the source brought, not the ones that were loaded", async () => {
    api.getDnsSource.mockResolvedValue({ url: "", version: "", remarks: "" });
    const imported = [
      { server: "77.88.8.8", domains: "geosite:cn", outbound: "direct" },
      { server: "1.0.0.1", domains: "", outbound: "proxy" },
    ];
    api.getDnsRules.mockResolvedValue({ rules: imported });
    const w = mountWithApp(Dns);
    await flushPromises();

    const panel = w.findComponent(RuleSource);
    expect(panel.exists()).toBe(true);
    await panel.get(".v-expansion-panel-title").trigger("click");
    await flushPromises();
    await panel
      .get('input[type="text"]')
      .setValue("https://example.test/dns.json");
    await flushPromises();
    const apply = w
      .findAll("button")
      .find((b) => b.text().trim() === en.ruleSource.import);
    await apply!.trigger("click");
    await flushPromises();

    expect(api.putDnsSource).toHaveBeenCalledWith({
      url: "https://example.test/dns.json",
    });
    // the form follows the import rather than keeping the previous contents
    expect(servers(w).map((input) => input.element.value)).toEqual([
      "77.88.8.8",
      "1.0.0.1",
    ]);
  });
});
