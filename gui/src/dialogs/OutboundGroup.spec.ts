// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { flushPromises, type VueWrapper } from "@vue/test-utils";
import { VSelect } from "vuetify/components";
import type * as Api from "@/api";
import { getOutbound, putOutbound } from "@/api";
import { mountWithApp } from "@/test/mount";
import OutboundGroup from "./OutboundGroup.vue";

vi.mock("@/api", async (original) => ({
  ...(await original<typeof Api>()),
  getOutbound: vi.fn(),
  putOutbound: vi.fn(),
}));

let wrapper: VueWrapper;
beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(putOutbound).mockResolvedValue(undefined);
});
afterEach(() => wrapper?.unmount());

test("a group that fails to load closes instead of offering the defaults for saving", async () => {
  vi.mocked(getOutbound).mockRejectedValue(new Error("backend is down"));

  wrapper = mountWithApp(OutboundGroup, { props: { outbound: "proxy" } });
  await flushPromises();

  expect(wrapper.get(".v-card-title").text()).toContain("proxy");
  expect(wrapper.get(".v-card-title").text()).not.toContain("PROXY");
  // Saving the defaults over a group whose real settings never loaded would
  // replace a working probe URL and interval with empty strings.
  expect(vi.mocked(putOutbound)).not.toHaveBeenCalled();
  expect(wrapper.emitted("close")).toEqual([[]]);
});

test("a loaded group can be saved", async () => {
  vi.mocked(getOutbound).mockResolvedValue({
    setting: {
      probeURL: "https://probe.test",
      probeInterval: "10s",
      type: "leastping",
    },
  });

  wrapper = mountWithApp(OutboundGroup, { props: { outbound: "proxy" } });
  await flushPromises();

  expect(wrapper.emitted("close")).toBeUndefined();
  const save = wrapper
    .findAll("button")
    .find((b) => b.text().trim() === "Save");
  expect(save).toBeDefined();
  await save!.trigger("click");
  await flushPromises();

  expect(vi.mocked(putOutbound)).toHaveBeenCalledWith({
    outbound: "proxy",
    setting: {
      probeURL: "https://probe.test",
      probeInterval: "10s",
      type: "leastping",
    },
  });
  expect(wrapper.emitted("close")).toEqual([[true]]);
});

test.each(["leastping", "leastload", "roundrobin", "random"])(
  "saves and restores the native %s strategy",
  async (strategy) => {
    vi.clearAllMocks();
    const setting = {
      probeURL: "https://www.gstatic.com/generate_204",
      probeInterval: "60s",
      type: "leastping",
    };
    vi.mocked(getOutbound).mockResolvedValue({ setting });
    vi.mocked(putOutbound).mockResolvedValue(undefined);
    wrapper = mountWithApp(OutboundGroup, { props: { outbound: "proxy" } });
    await flushPromises();
    const select = wrapper.getComponent(VSelect);
    expect(select.props("items")).toEqual(
      expect.arrayContaining([expect.objectContaining({ value: strategy })]),
    );
    select.vm.$emit("update:modelValue", strategy);
    await wrapper
      .findAll("button")
      .find((button) => button.text() === "Save")!
      .trigger("click");
    await flushPromises();
    expect(putOutbound).toHaveBeenCalledWith({
      outbound: "proxy",
      setting: { ...setting, type: strategy },
    });
    expect(wrapper.emitted("close")).toEqual([[true]]);

    wrapper.unmount();
    vi.mocked(getOutbound).mockResolvedValue({
      setting: { ...setting, type: strategy },
    });
    wrapper = mountWithApp(OutboundGroup, { props: { outbound: "proxy" } });
    await flushPromises();
    expect(wrapper.getComponent(VSelect).props("modelValue")).toBe(strategy);
  },
);
