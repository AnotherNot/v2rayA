// @vitest-environment happy-dom
import { afterEach, expect, test } from "vitest";
import { enableAutoUnmount, flushPromises } from "@vue/test-utils";
import { VSelect } from "vuetify/components";
import { mountWithApp } from "@/test/mount";
import { useAppStore } from "@/stores/app";
import en from "@/locales/en";
import RoutingForm from "./RoutingForm.vue";

enableAutoUnmount(afterEach);

interface Option {
  value: string;
  title: string;
  props?: { subtitle?: string; disabled?: boolean };
}

async function mountForm(
  modelValue: string,
  outbounds: string[],
  connected: { outbound?: string }[],
) {
  const wrapper = mountWithApp(RoutingForm, { props: { modelValue } });
  const store = useAppStore();
  store.setOutbounds(outbounds);
  store.connectedServer = connected.map((which, index) => ({
    _type: "server" as const,
    id: index + 1,
    ...which,
  }));
  await flushPromises();
  return wrapper;
}

test("lists every group in order, showing and disabling empty and invalid ones", async () => {
  const wrapper = await mountForm(
    "default: work\ndomain(full: example.com) -> direct\n",
    ["proxy", "work", "empty", "bad-name"],
    [{ outbound: "" }, { outbound: "work" }],
  );
  const options = wrapper.findComponent(VSelect).props("items") as Option[];
  expect(options.map((option) => option.value)).toEqual([
    "proxy",
    "work",
    "empty",
    "bad-name",
    "direct",
    "block",
  ]);
  const byValue = (value: string) =>
    options.find((option) => option.value === value)!;
  expect(byValue("proxy").props?.disabled).toBeFalsy();
  expect(byValue("work").props?.disabled).toBeFalsy();
  expect(byValue("work").props?.subtitle).toBe(
    en.routingA.form.connectedServers.replace("{n}", "1"),
  );
  expect(byValue("empty").props?.disabled).toBe(true);
  expect(byValue("empty").props?.subtitle).toBe(
    en.routingA.form.noConnectedServers,
  );
  expect(byValue("bad-name").props?.disabled).toBe(true);
  expect(byValue("bad-name").props?.subtitle).toBe(
    en.routingA.form.invalidGroupName,
  );
  expect(byValue("direct").props?.disabled).toBeFalsy();
  expect(byValue("block").props?.disabled).toBeFalsy();
  expect(wrapper.find('[data-testid="routing-default-warning"]').exists()).toBe(
    false,
  );
});

test("renders an empty group as a disabled option that cannot be picked", async () => {
  const wrapper = await mountForm(
    "default: direct\n",
    ["proxy", "empty"],
    [{ outbound: "proxy" }],
  );
  await wrapper.findComponent(VSelect).find(".v-field").trigger("mousedown");
  await flushPromises();
  const items = [
    ...document.body.querySelectorAll<HTMLElement>(".v-list-item"),
  ];
  const empty = items.find((item) => item.textContent?.includes("empty"));
  expect(empty).toBeDefined();
  expect(empty!.classList.contains("v-list-item--disabled")).toBe(true);
  const before = wrapper.emitted("update:modelValue");
  empty!.click();
  await flushPromises();
  expect(wrapper.emitted("update:modelValue")).toEqual(before);
});

test.each([
  ["empty", 'Group "empty" has no connected servers.'],
  ["bad-name", en.routingA.form.groupInvalid.replace("{outbound}", "bad-name")],
  ["missing", en.routingA.form.groupMissing.replace("{outbound}", "missing")],
])("warns and blocks an unusable default outbound: %s", async (name, text) => {
  const wrapper = await mountForm(
    `default: ${name}\n`,
    ["proxy", "empty", "bad-name"],
    [{ outbound: "proxy" }],
  );
  const warning = wrapper.get('[data-testid="routing-default-warning"]');
  expect(warning.text()).toContain(name);
  if (name === "empty") expect(warning.text()).toBe(text);
});

test("warns about rules that reference an unavailable group, but not custom outbounds", async () => {
  const wrapper = await mountForm(
    "default: direct\ndomain(full: example.com) -> empty\n",
    ["proxy", "empty"],
    [{ outbound: "proxy" }],
  );
  const warning = wrapper.get('[data-testid="routing-rules-warning"]');
  expect(warning.text()).toContain(
    en.routingA.form.groupEmpty.replace("{outbound}", "empty"),
  );
  expect(warning.text()).toContain("example.com");
  expect(warning.text()).toContain("empty");

  const custom = await mountForm(
    "default: direct\noutbound: office = socks(address: 192.168.1.10, port: 1080)\ndomain(full: example.com) -> office\n",
    ["proxy"],
    [],
  );
  expect(custom.find('[data-testid="routing-rules-warning"]').exists()).toBe(
    false,
  );
});
