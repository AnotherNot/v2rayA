// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { defineComponent, h } from "vue";
import { flushPromises } from "@vue/test-utils";
import type * as Api from "@/api";
import { deleteOutbound, getRoutingA, postOutbound } from "@/api";
import {
  closeAllDialogs,
  closeDialog,
  dialogState,
} from "@/composables/useDialog";
import { closeAllNotices, noticeState } from "@/composables/useNotify";
import { mountWithApp } from "@/test/mount";
import { useAppStore } from "@/stores/app";
import en from "@/locales/en";
import { useOutboundGroups, type OutboundGroups } from "./useOutboundGroups";

vi.mock("@/api", async (original) => ({
  ...(await original<typeof Api>()),
  getOutbounds: vi.fn(),
  postOutbound: vi.fn(),
  deleteOutbound: vi.fn(),
  getRoutingA: vi.fn(),
}));
vi.mock("@/api/connect", () => ({
  watchConnected: vi.fn((request: Promise<unknown>) => request),
}));

let groups: OutboundGroups;

function mountGroups() {
  const Host = defineComponent({
    setup() {
      groups = useOutboundGroups();
      return () => h("div");
    },
  });
  return mountWithApp(Host);
}

beforeEach(() => {
  vi.clearAllMocks();
  closeAllDialogs();
  closeAllNotices();
  vi.mocked(getRoutingA).mockResolvedValue({ routingA: "default: proxy" });
  vi.mocked(deleteOutbound).mockResolvedValue({ outbounds: ["proxy"] });
});
afterEach(() => {
  closeAllDialogs();
  closeAllNotices();
});

test("the add prompt validates the trimmed name before sending the trimmed value", async () => {
  const wrapper = mountGroups();
  useAppStore().setOutbounds(["proxy", "Existing"]);
  const pending = groups.add();
  await flushPromises();
  const entry = dialogState.stack.at(-1)!;
  const input = entry.props.input as {
    maxlength: number;
    validate: (value: string) => string | true;
  };
  expect(input.maxlength).toBe(10);
  expect(input.validate("")).toBe(en.outbound.nameRequired);
  expect(input.validate("   ")).toBe(en.outbound.nameRequired);
  expect(input.validate("1st")).toBe(en.outbound.nameInvalid);
  expect(input.validate("my-group")).toBe(en.outbound.nameInvalid);
  expect(input.validate("abcdefghijk")).toBe(en.outbound.nameInvalid);
  expect(input.validate("Proxy")).toBe(en.outbound.nameReserved);
  expect(input.validate("PROXY")).toBe(en.outbound.nameReserved);
  expect(input.validate("existing")).toBe(en.outbound.nameDuplicate);
  expect(input.validate("  Group_1  ")).toBe(true);

  vi.mocked(postOutbound).mockResolvedValue({
    outbounds: ["proxy", "Existing", "Group_1"],
  });
  closeDialog(entry.id, "  Group_1  ");
  expect(await pending).toBe(true);
  expect(postOutbound).toHaveBeenCalledWith(
    { outbound: "Group_1" },
    expect.objectContaining({ signal: expect.any(AbortSignal) }),
  );
  expect(useAppStore().outbounds).toContain("Group_1");
  wrapper.unmount();
});

test("deleting a group used by RoutingA warns with its rules and never calls the API", async () => {
  vi.mocked(getRoutingA).mockResolvedValue({
    routingA:
      "default: used\ndomain(full: example.com) -> used\nnetwork(tcp, udp) -> direct\n",
  });
  const wrapper = mountGroups();
  expect(await groups.remove("used")).toBe(false);
  expect(deleteOutbound).not.toHaveBeenCalled();
  expect(dialogState.stack).toHaveLength(0);
  expect(noticeState.current?.kind).toBe("warning");
  expect(noticeState.current?.text).toContain("used");
  expect(noticeState.current?.text).toContain("default: used");
  expect(noticeState.current?.text).toContain(
    "domain(full: example.com) -> used",
  );
  wrapper.unmount();
});

test("an unused group is confirmed and deleted, with backend refusal shown", async () => {
  const wrapper = mountGroups();
  const pending = groups.remove("Spare");
  await flushPromises();
  const entry = dialogState.stack.at(-1)!;
  closeDialog(entry.id, true);
  expect(await pending).toBe(true);
  expect(deleteOutbound).toHaveBeenCalledWith({ outbound: "Spare" });
  expect(noticeState.current?.text).toBe(en.outbound.deleted);
  closeAllNotices();

  vi.mocked(deleteOutbound).mockRejectedValueOnce(new Error("in use"));
  const refused = groups.remove("Spare");
  await flushPromises();
  const second = dialogState.stack.at(-1)!;
  closeDialog(second.id, true);
  expect(await refused).toBe(false);
  expect(noticeState.current?.text).toContain("in use");
  wrapper.unmount();
});
