// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import {
  DOMWrapper,
  enableAutoUnmount,
  flushPromises,
  type VueWrapper,
} from "@vue/test-utils";
import { mountWithApp } from "@/test/mount";
import { closeAllDialogs } from "@/composables/useDialog";
import { closeAllNotices, noticeState } from "@/composables/useNotify";
import DialogHost from "@/components/hosts/DialogHost.vue";
import ConfirmDialog from "@/components/hosts/ConfirmDialog.vue";
import en from "@/locales/en";
import type { GeoAsset } from "@/api/types";
import GeoAssets from "./GeoAssets.vue";
import GeoPicker from "./routingA/GeoPicker.vue";

const api = vi.hoisted(() => ({
  getGeoAssets: vi.fn(),
  getSetting: vi.fn(),
  getRemoteGFWListVersion: vi.fn(),
  putGfwList: vi.fn(),
  deleteGfwList: vi.fn(),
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

const button = (wrapper: Pick<VueWrapper, "findAll">, label: string) =>
  wrapper.findAll("button").find((item) => item.text().trim() === label)!;
const settle = async () => {
  await flushPromises();
  await flushPromises();
};
const row = (wrapper: VueWrapper, name: string) =>
  wrapper.get(`[data-asset="${name}"]`);

function mockDefaults() {
  api.getGeoAssets.mockResolvedValue({ assets: structuredClone(ALL_ASSETS) });
  api.getSetting.mockResolvedValue({
    setting: {},
    localBlocklistVersion: "2026-12-15",
    localGeositeVersion: "2026-09-28",
  });
  api.getRemoteGFWListVersion.mockResolvedValue({
    remoteBlocklistVersion: "2026-12-15",
  });
  api.putGfwList.mockResolvedValue({ localBlocklistVersion: "2026-12-15" });
  api.deleteGfwList.mockResolvedValue(undefined);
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
}

enableAutoUnmount(afterEach);
beforeEach(() => {
  for (const fn of Object.values(api)) fn.mockReset();
  clipboard.copyText.mockReset();
  mockDefaults();
});
afterEach(() => {
  closeAllDialogs();
  closeAllNotices();
  vi.restoreAllMocks();
});

async function mountPanel() {
  const wrapper = mountWithApp(GeoAssets);
  await settle();
  return wrapper;
}

describe("GeoAssets", () => {
  test("shows a loading indicator until the asset request settles", async () => {
    let resolve!: (value: unknown) => void;
    api.getGeoAssets.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    const wrapper = mountWithApp(GeoAssets);
    await flushPromises();
    expect(wrapper.find('[aria-label="Loading geo assets"]').exists()).toBe(
      true,
    );
    resolve({ assets: structuredClone(ALL_ASSETS) });
    await settle();
    expect(wrapper.find('[aria-label="Loading geo assets"]').exists()).toBe(
      false,
    );
    expect(wrapper.findAll('[data-testid="geo-asset"]')).toHaveLength(3);
  });

  test("lists all three assets with state, size, date, counts and versions", async () => {
    const wrapper = await mountPanel();
    expect(api.getGeoAssets).toHaveBeenCalledOnce();
    expect(api.getSetting).toHaveBeenCalledOnce();
    expect(api.getRemoteGFWListVersion).toHaveBeenCalledOnce();
    const rows = wrapper.findAll('[data-testid="geo-asset"]');
    expect(rows).toHaveLength(3);
    expect(rows.map((item) => item.attributes("data-asset"))).toEqual([
      "geosite.dat",
      "LoyalsoldierSite.dat",
      "geoip.dat",
    ]);
    expect(row(wrapper, "geosite.dat").text()).toContain("Available");
    expect(row(wrapper, "geosite.dat").text()).toContain("2.2 MB");
    expect(row(wrapper, "geosite.dat").text()).toContain(
      new Date("2026-09-28T20:34:24Z").toLocaleString(),
    );
    expect(row(wrapper, "geosite.dat").text()).toContain(
      "1542 categories, 109702 entries",
    );
    expect(row(wrapper, "geosite.dat").text()).toContain("2026-09-28");
    expect(row(wrapper, "LoyalsoldierSite.dat").text()).toContain("11.3 MB");
    expect(row(wrapper, "LoyalsoldierSite.dat").text()).toContain("2026-12-15");
    expect(row(wrapper, "geoip.dat").text()).toContain("22.2 MB");
    expect(row(wrapper, "geoip.dat").text()).toContain("IP addresses");
    // geoip has no version source in the service
    expect(row(wrapper, "geoip.dat").text()).not.toContain("Local version");
  });

  test("formats bytes and dates, falling back to an unparsable date", async () => {
    api.getGeoAssets.mockResolvedValue({
      assets: [
        {
          name: "geosite.dat",
          kind: "site",
          available: true,
          size: 512,
          mtime: "not-a-date",
          tags: 0,
          entries: 0,
        },
        {
          name: "LoyalsoldierSite.dat",
          kind: "site",
          available: true,
          size: 1536,
          mtime: "2026-12-15T22:04:00Z",
        },
      ],
    });
    const wrapper = await mountPanel();
    expect(row(wrapper, "geosite.dat").text()).toContain("512 B");
    expect(row(wrapper, "geosite.dat").text()).toContain("not-a-date");
    expect(row(wrapper, "geosite.dat").text()).toContain(
      "0 categories, 0 entries",
    );
    expect(row(wrapper, "LoyalsoldierSite.dat").text()).toContain("1.5 KB");
  });

  test("shows missing and unreadable states with error codes and no fake actions", async () => {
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
          errorCode: "GEO_ASSET_UNREADABLE",
        },
        {
          name: "geoip.dat",
          kind: "ip",
          available: false,
          errorCode: "GEO_ASSET_UNREADABLE",
        },
      ],
    });
    const wrapper = await mountPanel();
    expect(row(wrapper, "geosite.dat").text()).toContain("Missing");
    expect(row(wrapper, "geosite.dat").text()).toContain("GEO_ASSET_MISSING");
    expect(row(wrapper, "geosite.dat").text()).toContain(
      "Geo file geosite.dat is missing.",
    );
    expect(row(wrapper, "LoyalsoldierSite.dat").text()).toContain("Unreadable");
    expect(row(wrapper, "LoyalsoldierSite.dat").text()).toContain(
      "GEO_ASSET_UNREADABLE",
    );
    expect(row(wrapper, "LoyalsoldierSite.dat").text()).toContain(
      "Geo file LoyalsoldierSite.dat could not be read.",
    );
    // only the blocklist asset has update actions; geoip gets an explanatory note
    expect(wrapper.findAll('[data-testid="geo-update"]')).toHaveLength(1);
    expect(
      row(wrapper, "LoyalsoldierSite.dat").find('[data-testid="geo-delete"]'),
    ).toBeTruthy();
    expect(row(wrapper, "geoip.dat").find("button").exists()).toBe(false);
    expect(row(wrapper, "geoip.dat").text()).toContain(
      "no separate update action",
    );
    expect(row(wrapper, "geosite.dat").find("button").exists()).toBe(false);
  });

  test("shows a load error with retry and refreshes with the refresh button", async () => {
    api.getGeoAssets.mockRejectedValueOnce(new Error("Offline"));
    const wrapper = await mountPanel();
    expect(wrapper.get('[data-testid="geo-assets-error"]').text()).toContain(
      "Could not load geo assets: Offline",
    );
    const retry = wrapper.get('[data-testid="geo-assets-retry"]');
    await retry.trigger("click");
    await settle();
    expect(wrapper.find('[data-testid="geo-assets-error"]').exists()).toBe(
      false,
    );
    expect(wrapper.findAll('[data-testid="geo-asset"]')).toHaveLength(3);

    api.getGeoAssets.mockResolvedValueOnce({
      assets: [
        {
          name: "geosite.dat",
          kind: "site",
          available: true,
          size: 1024,
          mtime: "2026-09-28T20:34:24Z",
        },
      ],
    });
    await wrapper.get('[data-testid="geo-assets-refresh"]').trigger("click");
    await settle();
    expect(api.getGeoAssets).toHaveBeenCalledTimes(3);
    expect(row(wrapper, "geosite.dat").text()).toContain("1.0 KB");
  });

  test("keeps assets visible when version requests fail", async () => {
    api.getSetting.mockRejectedValueOnce(new Error("settings down"));
    api.getRemoteGFWListVersion.mockRejectedValueOnce(new Error("GitHub down"));
    const wrapper = await mountPanel();
    expect(
      wrapper.get('[data-testid="geo-assets-versions-error"]').text(),
    ).toContain("Could not load local versions: settings down");
    expect(
      wrapper.get('[data-testid="geo-assets-remote-error"]').text(),
    ).toContain("Could not check the remote version: GitHub down");
    expect(wrapper.findAll('[data-testid="geo-asset"]')).toHaveLength(3);
    expect(row(wrapper, "geosite.dat").text()).toContain("Not reported");
  });

  test("updates the blocklist, reports success and refreshes", async () => {
    const wrapper = await mountPanel();
    await wrapper.get('[data-testid="geo-update"]').trigger("click");
    await settle();
    expect(api.putGfwList).toHaveBeenCalledWith({ downloadLink: "" });
    expect(noticeState.current?.kind).toBe("success");
    expect(noticeState.current?.text).toBe(en.gfwList.updated);
    expect(api.getGeoAssets).toHaveBeenCalledTimes(2);
    expect(api.getSetting).toHaveBeenCalledTimes(2);
  });

  test("reports already up to date without treating it as a failure", async () => {
    api.putGfwList.mockResolvedValueOnce({
      localBlocklistVersion: "2026-12-15",
      alreadyUpToDate: true,
    });
    const wrapper = await mountPanel();
    await wrapper.get('[data-testid="geo-update"]').trigger("click");
    await settle();
    expect(noticeState.current?.kind).toBe("info");
    expect(noticeState.current?.text).toContain("already the latest version");
    expect(noticeState.current?.text).toContain("2026-12-15");
  });

  test("reports an update failure and does not refresh", async () => {
    api.putGfwList.mockRejectedValueOnce(new Error("GitHub unreachable"));
    const wrapper = await mountPanel();
    await wrapper.get('[data-testid="geo-update"]').trigger("click");
    await settle();
    expect(noticeState.current?.kind).toBe("warning");
    expect(noticeState.current?.text).toContain(
      "Failed to update blocklist data: GitHub unreachable",
    );
    expect(api.getGeoAssets).toHaveBeenCalledOnce();
  });

  test("deletes the blocklist only after confirmation", async () => {
    const wrapper = await mountPanel();
    const host = mountWithApp(DialogHost);
    await settle();
    await wrapper.get('[data-testid="geo-delete"]').trigger("click");
    await settle();
    expect(host.findAllComponents(ConfirmDialog)).toHaveLength(1);
    const confirmDialog = () =>
      new DOMWrapper(document.querySelector('[role="dialog"]')!);
    await button(confirmDialog(), en.operations.cancel).trigger("click");
    await settle();
    expect(api.deleteGfwList).not.toHaveBeenCalled();

    await wrapper.get('[data-testid="geo-delete"]').trigger("click");
    await settle();
    await button(confirmDialog(), en.operations.delete).trigger("click");
    await settle();
    expect(api.deleteGfwList).toHaveBeenCalledOnce();
    expect(noticeState.current?.kind).toBe("success");
    expect(api.getGeoAssets).toHaveBeenCalledTimes(2);
  });

  test("opens the existing category picker and copies the chosen expression", async () => {
    const wrapper = await mountPanel();
    const host = mountWithApp(DialogHost);
    await settle();
    await wrapper.get('[data-testid="geo-assets-picker"]').trigger("click");
    await settle();
    const picker = host.getComponent(GeoPicker);
    await settle();
    await picker.get('[data-testid="geo-tag"]').trigger("click");
    await settle();
    await picker.get('[data-testid="geo-insert"]').trigger("click");
    await settle();
    expect(host.findComponent(GeoPicker).exists()).toBe(false);
    expect(wrapper.get('[data-testid="geo-assets-picked"]').text()).toContain(
      "geosite:google",
    );
    await wrapper.get('[data-testid="geo-assets-copy"]').trigger("click");
    await settle();
    expect(clipboard.copyText).toHaveBeenCalledWith("geosite:google");
    expect(noticeState.current?.text).toBe(en.geoAssets.copied);
  });

  test("emits close and reports whether the blocklist changed", async () => {
    const wrapper = await mountPanel();
    await wrapper.get('[data-testid="geo-assets-close"]').trigger("click");
    expect(wrapper.emitted("close")).toEqual([[false]]);

    await wrapper.get('[data-testid="geo-update"]').trigger("click");
    await settle();
    await wrapper.get('[data-testid="geo-assets-close"]').trigger("click");
    expect(wrapper.emitted("close")?.at(-1)).toEqual([true]);
  });
});
