// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import {
  enableAutoUnmount,
  flushPromises,
  type VueWrapper,
} from "@vue/test-utils";
import { VSelect } from "vuetify/components";
import { mountWithApp } from "@/test/mount";
import en from "@/locales/en";
import type { GeoAsset } from "@/api/types";
import GeoPicker from "./GeoPicker.vue";

const api = vi.hoisted(() => ({
  getGeoAssets: vi.fn(),
  getGeoTags: vi.fn(),
  getGeoTag: vi.fn(),
  getGeoDomains: vi.fn(),
}));
vi.mock("@/api", () => api);
const clipboard = vi.hoisted(() => ({ copyText: vi.fn() }));
vi.mock("@/lib/clipboard", () => clipboard);

const ALL_ASSETS: GeoAsset[] = [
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
];

function mockDefaults() {
  api.getGeoAssets.mockResolvedValue({ assets: ALL_ASSETS });
  api.getGeoTags.mockImplementation(async ({ file }: { file: string }) => ({
    file,
    kind: file === "geoip.dat" ? "ip" : "site",
    total: 1,
    offset: 0,
    limit: 50,
    tags: [
      file === "geoip.dat"
        ? { name: "PRIVATE", count: 18 }
        : {
            name: "GOOGLE",
            count: 964,
            attrs: ["ads", "cn"],
            attrCounts: { ads: 54, cn: 126 },
          },
    ],
  }));
  api.getGeoTag.mockImplementation(
    async ({ file, name }: { file: string; name: string }) => ({
      file,
      kind: file === "geoip.dat" ? "ip" : "site",
      tag: name,
      count: file === "geoip.dat" ? 18 : 964,
      filteredCount: file === "geoip.dat" ? 18 : 964,
      attrs: file === "geoip.dat" ? {} : { "!cn": 7, ads: 54, cn: 126 },
      offset: 0,
      limit: 50,
      entries:
        file === "geoip.dat"
          ? [{ value: "10.0.0.0/8" }]
          : [{ value: "www.google.com", type: "domain", attrs: ["cn"] }],
    }),
  );
  api.getGeoDomains.mockResolvedValue({
    file: "geosite.dat",
    kind: "site",
    q: "",
    total: 0,
    offset: 0,
    limit: 50,
    matches: [],
  });
}

async function settle() {
  await flushPromises();
  await flushPromises();
}
async function mountPicker(kind: "any" | "site" | "ip" = "any") {
  const wrapper = mountWithApp(GeoPicker, { props: { kind } });
  await settle();
  return wrapper;
}
const button = (wrapper: Pick<VueWrapper, "findAll">, label: string) =>
  wrapper.findAll("button").find((item) => item.text() === label)!;

enableAutoUnmount(afterEach);
beforeEach(() => {
  for (const fn of Object.values(api)) fn.mockReset();
  clipboard.copyText.mockReset();
  mockDefaults();
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("GeoPicker", () => {
  test("loads assets, shows metadata and lists categories for a locked site kind", async () => {
    const wrapper = await mountPicker("site");
    expect(api.getGeoAssets).toHaveBeenCalledOnce();
    expect(api.getGeoTags).toHaveBeenCalledWith(
      expect.objectContaining({
        file: "geosite.dat",
        q: undefined,
        limit: 50,
        offset: 0,
      }),
    );
    const tags = wrapper.findAll('[data-testid="geo-tag"]');
    expect(tags).toHaveLength(1);
    expect(tags[0].text()).toContain("GOOGLE");
    expect(tags[0].text()).toContain("964 entries");
    expect(tags[0].text()).toContain("ads");
    const info = wrapper.get('[data-testid="geo-asset-info"]');
    expect(info.text()).toContain("2.2 MB");
    expect(info.text()).toContain(en.routingA.geoPicker.coreSkew);
    expect(wrapper.text()).not.toContain(en.routingA.geoPicker.ip);
    expect(
      wrapper.get('[data-testid="geo-insert"]').attributes("disabled"),
    ).toBeDefined();
    expect(clipboard.copyText).not.toHaveBeenCalled();
  });

  test("switches between site and ip assets when kind is any", async () => {
    const wrapper = await mountPicker("any");
    expect(
      wrapper
        .findAll("button")
        .some((el) => el.text() === en.routingA.geoPicker.ip),
    ).toBe(true);
    await button(wrapper, en.routingA.geoPicker.ip).trigger("click");
    await settle();
    expect(api.getGeoTags).toHaveBeenLastCalledWith(
      expect.objectContaining({ file: "geoip.dat" }),
    );
    expect(wrapper.get('[data-testid="geo-tag"]').text()).toContain("PRIVATE");
    expect(
      wrapper
        .findAll("button")
        .some((el) => el.text() === en.routingA.geoPicker.modeDomains),
    ).toBe(false);
    await button(wrapper, en.routingA.geoPicker.site).trigger("click");
    await settle();
    expect(api.getGeoTags).toHaveBeenLastCalledWith(
      expect.objectContaining({ file: "geosite.dat" }),
    );
  });

  test("shows missing and unreadable asset states and disables the list", async () => {
    api.getGeoAssets.mockResolvedValue({
      assets: [
        {
          ...ALL_ASSETS[0],
          available: false,
          errorCode: "GEO_ASSET_MISSING",
        },
        { ...ALL_ASSETS[1], available: false, errorCode: "GEO_ASSET_MISSING" },
        {
          ...ALL_ASSETS[2],
          available: false,
          errorCode: "GEO_ASSET_UNREADABLE",
        },
      ],
    });
    const wrapper = await mountPicker("any");
    expect(api.getGeoTags).not.toHaveBeenCalled();
    const alert = wrapper.get('[data-testid="geo-asset-error"]');
    expect(alert.text()).toContain("Geo file geosite.dat is missing.");
    expect(alert.text()).toContain(en.routingA.geoPicker.assetMissingHint);
    expect(
      wrapper.get('[data-testid="geo-insert"]').attributes("disabled"),
    ).toBeDefined();
    expect(
      wrapper.get('[data-testid="geo-search"] input').attributes("disabled"),
    ).toBeDefined();
    await button(wrapper, en.routingA.geoPicker.ip).trigger("click");
    await settle();
    expect(wrapper.get('[data-testid="geo-asset-error"]').text()).toContain(
      "Geo file geoip.dat could not be read.",
    );
    expect(wrapper.get('[data-testid="geo-asset-error"]').text()).toContain(
      en.routingA.geoPicker.assetUnreadableHint,
    );
    expect(api.getGeoTags).not.toHaveBeenCalled();
  });

  test("shows an assets load error and retries", async () => {
    api.getGeoAssets.mockRejectedValueOnce(new Error("Offline"));
    const wrapper = await mountPicker("site");
    expect(wrapper.get('[data-testid="geo-assets-error"]').text()).toContain(
      "Offline",
    );
    await wrapper.get('[data-testid="geo-assets-retry"]').trigger("click");
    await settle();
    expect(api.getGeoAssets).toHaveBeenCalledTimes(2);
    expect(api.getGeoTags).toHaveBeenCalledOnce();
  });

  test("debounces tag search and reloads the first page", async () => {
    const wrapper = await mountPicker("site");
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    api.getGeoTags.mockResolvedValueOnce({
      file: "geosite.dat",
      kind: "site",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "APPLE", count: 1785 }],
    });
    const input = wrapper.get('[data-testid="geo-search"] input');
    await input.setValue("app");
    expect(api.getGeoTags).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(199);
    expect(api.getGeoTags).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    vi.useRealTimers();
    await settle();
    expect(api.getGeoTags).toHaveBeenCalledTimes(2);
    expect(api.getGeoTags).toHaveBeenLastCalledWith(
      expect.objectContaining({ file: "geosite.dat", q: "app", offset: 0 }),
    );
    expect(wrapper.get('[data-testid="geo-tag"]').text()).toContain("APPLE");
  });

  test("loads more categories and appends the next page", async () => {
    api.getGeoTags.mockImplementation(
      async ({ offset = 0 }: { offset?: number }) => ({
        file: "geosite.dat",
        kind: "site",
        total: 3,
        offset,
        limit: 50,
        tags:
          offset === 0
            ? [
                { name: "ALPHA", count: 1 },
                { name: "BETA", count: 2 },
              ]
            : [{ name: "GAMMA", count: 3 }],
      }),
    );
    const wrapper = await mountPicker("site");
    expect(wrapper.findAll('[data-testid="geo-tag"]')).toHaveLength(2);
    await wrapper.get('[data-testid="geo-tags-more"]').trigger("click");
    await settle();
    expect(api.getGeoTags).toHaveBeenLastCalledWith(
      expect.objectContaining({ offset: 2 }),
    );
    expect(wrapper.findAll('[data-testid="geo-tag"]')).toHaveLength(3);
    expect(wrapper.text()).toContain("GAMMA");
    expect(wrapper.find('[data-testid="geo-tags-more"]').exists()).toBe(false);
  });

  test("selects a category, pages entries, toggles AND attributes and emits the expression", async () => {
    const entries = [
      { value: "www.google.com", type: "domain", attrs: ["cn"] },
      { value: "mail.google.com", type: "domain" },
      { value: "google.com", type: "domain", attrs: ["ads"] },
    ];
    const base = {
      file: "geosite.dat",
      kind: "site",
      tag: "GOOGLE",
      count: 964,
      filteredCount: 3,
      attrs: { "!cn": 7, ads: 54, cn: 126 },
      offset: 0,
      limit: 50,
      entries,
    };
    api.getGeoTag.mockImplementation(
      async ({ attr, offset = 0 }: { attr?: string; offset?: number }) => {
        if (attr === "cn@ads")
          return { ...base, filteredCount: 0, entries: [] };
        if (attr === "cn")
          return { ...base, filteredCount: 126, entries: entries.slice(0, 2) };
        if (offset === 2)
          return { ...base, filteredCount: 3, entries: entries.slice(2) };
        return { ...base, entries: entries.slice(0, 2) };
      },
    );
    const wrapper = await mountPicker("site");
    await wrapper.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    expect(api.getGeoTag).toHaveBeenLastCalledWith(
      expect.objectContaining({
        file: "geosite.dat",
        name: "GOOGLE",
        attr: undefined,
        q: undefined,
        limit: 50,
        offset: 0,
      }),
    );
    expect(wrapper.text()).toContain("www.google.com");
    expect(wrapper.text()).toContain(en.routingA.geoPicker.types.domain);
    expect(wrapper.findAll('[data-testid="geo-entry"]')).toHaveLength(2);

    await wrapper.get('[data-testid="geo-preview-more"]').trigger("click");
    await settle();
    expect(api.getGeoTag).toHaveBeenLastCalledWith(
      expect.objectContaining({ offset: 2 }),
    );
    expect(wrapper.findAll('[data-testid="geo-entry"]')).toHaveLength(3);

    const chip = (label: string) =>
      wrapper
        .findAll('[data-testid="geo-attr-chip"]')
        .find((item) => item.text().startsWith(label))!;
    await chip("cn:").trigger("click");
    await settle();
    expect(api.getGeoTag).toHaveBeenLastCalledWith(
      expect.objectContaining({ attr: "cn", offset: 0 }),
    );
    expect(chip("cn:").attributes("aria-pressed")).toBe("true");
    expect(wrapper.findAll('[data-testid="geo-entry"]')).toHaveLength(2);
    expect(wrapper.get('[data-testid="geo-expression"]').text()).toBe(
      "geosite:google@cn",
    );

    await chip("ads:").trigger("click");
    await settle();
    expect(api.getGeoTag).toHaveBeenLastCalledWith(
      expect.objectContaining({ attr: "cn@ads", offset: 0 }),
    );
    expect(wrapper.get('[data-testid="geo-preview-empty"]').text()).toBe(
      en.routingA.geoPicker.noResults,
    );
    expect(wrapper.get('[data-testid="geo-expression"]').text()).toBe(
      "geosite:google@ads@cn",
    );

    await wrapper.get('[data-testid="geo-insert"]').trigger("click");
    expect(wrapper.emitted("close")).toEqual([
      [
        {
          kind: "site",
          file: "geosite.dat",
          tag: "GOOGLE",
          attrs: ["ads", "cn"],
          expression: "geosite:google@ads@cn",
        },
      ],
    ]);
  });

  test("searches grouped domains after two characters, pages them and previews an occurrence", async () => {
    const wrapper = await mountPicker("site");
    await button(wrapper, en.routingA.geoPicker.modeDomains).trigger("click");
    await settle();
    expect(wrapper.get('[data-testid="geo-domains-hint"]').text()).toBe(
      en.routingA.geoPicker.domainMinQuery,
    );
    expect(api.getGeoDomains).not.toHaveBeenCalled();

    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    api.getGeoDomains.mockImplementation(
      async ({ q, offset = 0 }: { q: string; offset?: number }) => ({
        file: "geosite.dat",
        kind: "site",
        q,
        total: 3,
        offset,
        limit: 50,
        matches:
          offset === 0
            ? [
                {
                  domain: "google.com",
                  occurrences: [
                    { tag: "GOOGLE", type: "domain", attrs: ["cn"] },
                    { tag: "GEOLOCATION-!CN", type: "domain" },
                  ],
                },
                {
                  domain: "google.co.jp",
                  occurrences: [{ tag: "GOOGLE", type: "domain" }],
                },
              ]
            : [
                {
                  domain: "gstatic.com",
                  occurrences: [{ tag: "GOOGLE", type: "domain" }],
                },
              ],
      }),
    );
    const input = wrapper.get('[data-testid="geo-search"] input');
    await input.setValue("g");
    await vi.advanceTimersByTimeAsync(200);
    expect(api.getGeoDomains).not.toHaveBeenCalled();
    await input.setValue("go");
    await vi.advanceTimersByTimeAsync(200);
    vi.useRealTimers();
    await settle();
    expect(api.getGeoDomains).toHaveBeenLastCalledWith(
      expect.objectContaining({
        file: "geosite.dat",
        q: "go",
        limit: 50,
        offset: 0,
      }),
    );
    expect(wrapper.text()).toContain("google.com");
    expect(wrapper.text()).toContain("google.co.jp");

    await wrapper.get('[data-testid="geo-domains-more"]').trigger("click");
    await settle();
    expect(api.getGeoDomains).toHaveBeenLastCalledWith(
      expect.objectContaining({ offset: 2 }),
    );
    expect(wrapper.text()).toContain("gstatic.com");
    expect(wrapper.find('[data-testid="geo-domains-more"]').exists()).toBe(
      false,
    );

    api.getGeoTag.mockResolvedValue({
      file: "geosite.dat",
      kind: "site",
      tag: "GEOLOCATION-!CN",
      count: 25018,
      filteredCount: 1,
      attrs: {},
      offset: 0,
      limit: 50,
      entries: [{ value: "accounts.google.com", type: "domain" }],
    });
    const occurrence = wrapper
      .findAll('[data-testid="geo-domain-tag"]')
      .find((item) => item.text().includes("GEOLOCATION-!CN"))!;
    await occurrence.trigger("click");
    await settle();
    expect(api.getGeoTag).toHaveBeenLastCalledWith(
      expect.objectContaining({ name: "GEOLOCATION-!CN", q: "go" }),
    );
    expect(wrapper.text()).toContain("accounts.google.com");
    expect(wrapper.get('[data-testid="geo-expression"]').text()).toBe(
      "geosite:geolocation-!cn",
    );
    expect(wrapper.text()).toContain("google.co.jp");
  });

  test("inserts ext expressions for LoyalsoldierSite.dat and geoip expressions for IP files", async () => {
    const wrapper = await mountPicker("site");
    api.getGeoTags.mockResolvedValue({
      file: "LoyalsoldierSite.dat",
      kind: "site",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "GFW", count: 4470 }],
    });
    const select = wrapper.findComponent(VSelect);
    await select.find(".v-field").trigger("mousedown");
    await flushPromises();
    const item = [
      ...document.body.querySelectorAll<HTMLElement>(".v-list-item"),
    ].find((el) => el.textContent?.includes("LoyalsoldierSite.dat"));
    expect(item).toBeDefined();
    item!.click();
    await settle();
    expect(api.getGeoTags).toHaveBeenLastCalledWith(
      expect.objectContaining({ file: "LoyalsoldierSite.dat" }),
    );
    await wrapper.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    expect(wrapper.get('[data-testid="geo-expression"]').text()).toBe(
      'ext:"LoyalsoldierSite.dat:gfw"',
    );
    await wrapper.get('[data-testid="geo-insert"]').trigger("click");
    expect(wrapper.emitted("close")).toEqual([
      [
        {
          kind: "site",
          file: "LoyalsoldierSite.dat",
          tag: "GFW",
          attrs: [],
          expression: 'ext:"LoyalsoldierSite.dat:gfw"',
        },
      ],
    ]);
    wrapper.unmount();

    api.getGeoTags.mockResolvedValue({
      file: "geoip.dat",
      kind: "ip",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "PRIVATE", count: 18 }],
    });
    const ipWrapper = await mountPicker("ip");
    await ipWrapper.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    expect(ipWrapper.text()).toContain("10.0.0.0/8");
    expect(ipWrapper.get('[data-testid="geo-expression"]').text()).toBe(
      "geoip:private",
    );
    await ipWrapper.get('[data-testid="geo-insert"]').trigger("click");
    expect(ipWrapper.emitted("close")).toEqual([
      [
        {
          kind: "ip",
          file: "geoip.dat",
          tag: "PRIVATE",
          attrs: [],
          expression: "geoip:private",
        },
      ],
    ]);
  });

  test("copies the expression and cancels with no selection", async () => {
    clipboard.copyText.mockResolvedValue(undefined);
    const wrapper = await mountPicker("site");
    await wrapper.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    await wrapper.get('[data-testid="geo-copy"]').trigger("click");
    await settle();
    expect(clipboard.copyText).toHaveBeenCalledWith("geosite:google");
    expect(wrapper.get('[data-testid="geo-copy"]').text()).toBe(
      en.routingA.geoPicker.copied,
    );
    await wrapper.get('[data-testid="geo-cancel"]').trigger("click");
    expect(wrapper.emitted("close")).toEqual([[]]);
  });

  test("ignores stale tag responses and cancels the search timer on unmount", async () => {
    const wrapper = await mountPicker("site");
    api.getGeoTags.mockReset();
    const resolvers: ((value: unknown) => void)[] = [];
    api.getGeoTags.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve);
        }),
    );
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const input = wrapper.get('[data-testid="geo-search"] input');
    await input.setValue("a");
    await vi.advanceTimersByTimeAsync(200);
    expect(resolvers).toHaveLength(1);
    await input.setValue("ab");
    await vi.advanceTimersByTimeAsync(200);
    expect(resolvers).toHaveLength(2);
    resolvers[1]({
      file: "geosite.dat",
      kind: "site",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "SECOND", count: 1 }],
    });
    await Promise.resolve();
    await Promise.resolve();
    resolvers[0]({
      file: "geosite.dat",
      kind: "site",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "FIRST", count: 1 }],
    });
    await Promise.resolve();
    await Promise.resolve();
    vi.useRealTimers();
    await settle();
    expect(wrapper.text()).toContain("SECOND");
    expect(wrapper.text()).not.toContain("FIRST");

    api.getGeoTags.mockResolvedValue({
      file: "geosite.dat",
      kind: "site",
      total: 1,
      offset: 0,
      limit: 50,
      tags: [{ name: "THIRD", count: 1 }],
    });
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const calls = api.getGeoTags.mock.calls.length;
    await input.setValue("abc");
    wrapper.unmount();
    await vi.advanceTimersByTimeAsync(200);
    expect(api.getGeoTags.mock.calls.length).toBe(calls);
    vi.useRealTimers();
  });
});
