// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import type * as Api from "@/api";
import type { Setting } from "@/api/types";
import { getSetting, getTouch } from "@/api";
import { closeAllDialogs, dialogState } from "@/composables/useDialog";
import { closeAllNotices } from "@/composables/useNotify";
import { mountWithApp } from "@/test/mount";
import en from "@/locales/en";
import DnsDialog from "@/dialogs/settings/Dns.vue";
import DashboardView from "./DashboardView.vue";

vi.mock("@/api", async (original) => ({
  ...(await original<typeof Api>()),
  getTouch: vi.fn(),
  getSetting: vi.fn(),
}));

beforeEach(() => {
  vi.mocked(getTouch).mockResolvedValue({
    running: false,
    networkPaused: false,
    touch: { servers: [], subscriptions: [], connectedServer: [] },
  });
  vi.mocked(getSetting).mockResolvedValue({
    setting: {} as Setting,
    localBlocklistVersion: "",
    localGeositeVersion: "",
  });
});
afterEach(() => {
  closeAllDialogs();
  closeAllNotices();
  vi.clearAllMocks();
});

test("the proxy group header explains RoutingA and links the docs", async () => {
  const wrapper = mountWithApp(DashboardView);
  await flushPromises();
  expect(wrapper.find(".v-card-title, h2").exists()).toBe(true);
  const help = wrapper.get(
    `button[aria-label="${en.operations.helpManual}: ${en.dashboard.proxyGroup}"]`,
  );
  await help.trigger("click");
  await flushPromises();
  const text = document.body.textContent ?? "";
  expect(text).toContain("default: proxy");
  expect(text).toContain("case-sensitive");
  expect(text).toContain("shown exactly as stored");
  expect(wrapper.find('a[href="#docs/routing"]').exists()).toBe(true);
  wrapper.unmount();
});

test("the splitting tile opens the DNS settings dialog", async () => {
  const wrapper = mountWithApp(DashboardView);
  await flushPromises();
  const dns = wrapper
    .findAll("button")
    .find((item) => item.text() === en.dns.title);
  expect(dns).toBeDefined();
  await dns!.trigger("click");
  await flushPromises();
  expect(dialogState.stack).toHaveLength(1);
  expect(dialogState.stack[0].component).toBe(DnsDialog);
  expect(dialogState.stack[0].width).toBe(640);
  wrapper.unmount();
});
