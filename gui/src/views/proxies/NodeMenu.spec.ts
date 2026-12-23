// @vitest-environment happy-dom
import { afterEach, expect, test } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { mountWithApp } from "@/test/mount";
import NodeMenu from "./NodeMenu.vue";

const originalWidth = window.innerWidth;
afterEach(() => {
  document.body.innerHTML = "";
  window.innerWidth = originalWidth;
});

test("names groups in the compact menu exactly as stored", async () => {
  window.innerWidth = 500;
  window.dispatchEvent(new Event("resize"));
  const wrapper = mountWithApp(NodeMenu, {
    props: {
      groups: ["proxy", "MiXeD"],
      memberGroups: [],
      local: false,
      disabled: false,
      testing: false,
    },
  });
  await flushPromises();
  await wrapper.get(".node-menu").trigger("click");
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
