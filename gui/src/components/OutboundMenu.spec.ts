// @vitest-environment happy-dom
import { afterEach, expect, test, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import type * as Api from "@/api";
import { mountWithApp } from "@/test/mount";
import { useAppStore } from "@/stores/app";
import OutboundMenu from "./OutboundMenu.vue";

vi.mock("@/api", async (original) => ({
  ...(await original<typeof Api>()),
  getOutbounds: vi.fn(),
  postOutbound: vi.fn(),
  deleteOutbound: vi.fn(),
  getRoutingA: vi.fn(),
}));

afterEach(() => {
  document.body.innerHTML = "";
});

test("shows the current group and the menu entries with their exact stored case", async () => {
  const wrapper = mountWithApp(OutboundMenu, { props: { variant: "chip" } });
  const store = useAppStore();
  store.setOutbounds(["proxy", "MiXeD"]);
  store.outboundName = "MiXeD";
  await flushPromises();

  expect(wrapper.get("button").text().trim()).toBe("MiXeD");
  expect(wrapper.get("button").text()).not.toContain("MIXED");
  await wrapper.get("button").trigger("click");
  await flushPromises();
  const titles = [
    ...document.body.querySelectorAll<HTMLElement>(".v-list-item-title"),
  ].map((item) => item.textContent?.trim());
  expect(titles).toContain("proxy");
  expect(titles).toContain("MiXeD");
  expect(titles).not.toContain("PROXY");
  expect(titles).not.toContain("MIXED");
  wrapper.unmount();
});
