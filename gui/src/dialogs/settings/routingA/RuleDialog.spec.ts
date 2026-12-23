// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { enableAutoUnmount, flushPromises } from "@vue/test-utils";
import { mountWithApp } from "@/test/mount";
import { closeAllDialogs } from "@/composables/useDialog";
import DialogHost from "@/components/hosts/DialogHost.vue";
import en from "@/locales/en";
import type { Entry } from "./rules";
import GeoPicker from "./GeoPicker.vue";
import RuleDialog from "./RuleDialog.vue";

const api = vi.hoisted(() => ({
  getGeoAssets: vi.fn(),
  getGeoTags: vi.fn(),
  getGeoTag: vi.fn(),
  getGeoDomains: vi.fn(),
}));
vi.mock("@/api", () => api);

async function settle() {
  await flushPromises();
  await flushPromises();
}
const button = (
  wrapper: Pick<ReturnType<typeof mountWithApp>, "findAll">,
  label: string,
) => wrapper.findAll("button").find((item) => item.text() === label)!;

const entry: Extract<Entry, { kind: "rule" }> = {
  kind: "rule",
  conditions: [
    {
      fn: "domain",
      args: ['ext:"LoyalsoldierSite.dat:gfw"', "full: example.com"],
    },
    { fn: "ip", args: ["geoip: private"] },
    { fn: "extern", args: ["domain"] },
  ],
  outbound: "proxy",
};

enableAutoUnmount(afterEach);
beforeEach(() => {
  for (const fn of Object.values(api)) fn.mockReset();
  api.getGeoAssets.mockResolvedValue({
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
  api.getGeoTags.mockResolvedValue({
    file: "geosite.dat",
    kind: "site",
    total: 1,
    offset: 0,
    limit: 50,
    tags: [{ name: "GOOGLE", count: 964, attrs: ["ads", "cn"] }],
  });
  api.getGeoTag.mockResolvedValue({
    file: "geosite.dat",
    kind: "site",
    tag: "GOOGLE",
    count: 964,
    filteredCount: 964,
    attrs: { ads: 54, cn: 126 },
    offset: 0,
    limit: 50,
    entries: [{ value: "www.google.com", type: "domain", attrs: ["cn"] }],
  });
  api.getGeoDomains.mockResolvedValue({
    file: "geosite.dat",
    kind: "site",
    q: "",
    total: 0,
    offset: 0,
    limit: 50,
    matches: [],
  });
});
afterEach(() => {
  closeAllDialogs();
  vi.restoreAllMocks();
});

test("offers the category picker for domain and ip conditions only and locks the kind", async () => {
  const dialog = mountWithApp(RuleDialog, {
    props: { entry, outbounds: ["proxy"] },
  });
  const host = mountWithApp(DialogHost);
  await settle();
  const pickers = dialog.findAll('[data-testid="rule-geo-picker"]');
  expect(pickers).toHaveLength(2);
  await pickers[1].trigger("click");
  await settle();
  expect(host.getComponent(GeoPicker).props("kind")).toBe("ip");
  await host
    .getComponent(GeoPicker)
    .get('[data-testid="geo-cancel"]')
    .trigger("click");
  await settle();
  expect(host.findComponent(GeoPicker).exists()).toBe(false);
  await dialog.findAll('[data-testid="rule-geo-picker"]')[0].trigger("click");
  await settle();
  expect(host.getComponent(GeoPicker).props("kind")).toBe("site");
});

test("appends the picked expression to existing arguments and saves the rule", async () => {
  const dialog = mountWithApp(RuleDialog, {
    props: { entry, outbounds: ["proxy"] },
  });
  const host = mountWithApp(DialogHost);
  await settle();
  await dialog.findAll('[data-testid="rule-geo-picker"]')[0].trigger("click");
  await settle();
  const picker = host.getComponent(GeoPicker);
  await settle();
  await picker.get('[data-testid="geo-tag"]').trigger("click");
  await settle();
  await picker.get('[data-testid="geo-insert"]').trigger("click");
  await settle();
  const input = dialog.get(".rule-condition__arguments input")
    .element as HTMLInputElement;
  expect(input.value).toBe(
    'ext:"LoyalsoldierSite.dat:gfw", full: example.com, geosite:google',
  );
  await button(dialog, en.operations.save).trigger("click");
  await settle();
  expect(dialog.emitted("close")).toEqual([
    [
      {
        kind: "rule",
        conditions: [
          {
            fn: "domain",
            args: [
              'ext:"LoyalsoldierSite.dat:gfw"',
              "full: example.com",
              "geosite:google",
            ],
          },
          { fn: "ip", args: ["geoip: private"] },
          { fn: "extern", args: ["domain"] },
        ],
        outbound: "proxy",
      },
    ],
  ]);
});

test("appends every picked expression comma-separated in one insertion", async () => {
  api.getGeoTags.mockResolvedValue({
    file: "geosite.dat",
    kind: "site",
    total: 2,
    offset: 0,
    limit: 50,
    tags: [
      { name: "GOOGLE", count: 964 },
      { name: "APPLE", count: 1785 },
    ],
  });
  const dialog = mountWithApp(RuleDialog, {
    props: { entry, outbounds: ["proxy"] },
  });
  const host = mountWithApp(DialogHost);
  await settle();
  await dialog.findAll('[data-testid="rule-geo-picker"]')[0].trigger("click");
  await settle();
  const picker = host.getComponent(GeoPicker);
  await settle();
  const rows = () => picker.findAll('[data-testid="geo-tag"]');
  await rows()[0].trigger("click");
  await settle();
  await rows()[1].trigger("click");
  await settle();
  await picker.get('[data-testid="geo-insert"]').trigger("click");
  await settle();
  const input = dialog.get(".rule-condition__arguments input")
    .element as HTMLInputElement;
  expect(input.value).toBe(
    'ext:"LoyalsoldierSite.dat:gfw", full: example.com, geosite:google, geosite:apple',
  );
  await button(dialog, en.operations.save).trigger("click");
  await settle();
  expect(dialog.emitted("close")).toEqual([
    [
      {
        kind: "rule",
        conditions: [
          {
            fn: "domain",
            args: [
              'ext:"LoyalsoldierSite.dat:gfw"',
              "full: example.com",
              "geosite:google",
              "geosite:apple",
            ],
          },
          { fn: "ip", args: ["geoip: private"] },
          { fn: "extern", args: ["domain"] },
        ],
        outbound: "proxy",
      },
    ],
  ]);
});
