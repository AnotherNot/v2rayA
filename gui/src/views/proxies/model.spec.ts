// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import type { VueWrapper } from "@vue/test-utils";
import type * as Api from "@/api";
import type * as Download from "@/lib/download";
import type { OutboundStatus, TouchResponse, Which } from "@/api/types";
import dayjs from "dayjs";
import utc from "dayjs/plugin/utc";
import timezone from "dayjs/plugin/timezone";
import { mountWithApp } from "@/test/mount";
import { groupMembers, useProxies } from "./model";
import { rowKey, sameWhich, whichKey, whichOf } from "../nodes/model";
import { fixture } from "./fixture";
import { closeAllNotices, noticeState } from "@/composables/useNotify";

const api = vi.hoisted(() => ({
  getTouch: vi.fn(),
  getNodeLatency: vi.fn(),
  getHttpSpeed: vi.fn(),
  putOutboundConnections: vi.fn(),
  getSharingAddress: vi.fn(),
}));
const lib = vi.hoisted(() => ({ copyText: vi.fn(), saveText: vi.fn() }));
vi.mock("@/api", async (original) => ({
  ...(await original<typeof Api>()),
  ...api,
}));
vi.mock("@/lib/clipboard", () => ({ copyText: lib.copyText }));
vi.mock("@/lib/download", async (original) => ({
  ...(await original<typeof Download>()),
  saveText: lib.saveText,
}));
dayjs.extend(utc);
dayjs.extend(timezone);
let response: TouchResponse;
let wrapper: VueWrapper;
let getModel = () => useProxies();
const mountModel = () =>
  mountWithApp(
    defineComponent({
      setup() {
        const model = useProxies();
        getModel = () => model;
        return () => h("div");
      },
    }),
  );
beforeEach(async () => {
  localStorage.clear();
  vi.clearAllMocks();
  response = fixture();
  api.getTouch.mockImplementation(async () => structuredClone(response));
  api.putOutboundConnections.mockImplementation(
    async ({ outbound, touches }) => {
      response.touch.connectedServer = [
        ...response.touch.connectedServer!.filter(
          (w) => (w.outbound ?? "proxy") !== outbound,
        ),
        ...touches.map((w: Which) => ({ ...w, outbound })),
      ];
      return structuredClone(response);
    },
  );
  api.getNodeLatency.mockResolvedValue({
    whiches: [
      { id: 1, _type: "subscriptionServer", sub: 0, pingLatency: "20ms" },
    ],
  });
  wrapper = mountModel();
  getModel().store.outboundName = "media";
  await getModel().sync();
});
afterEach(() => wrapper.unmount());

describe("proxy node management", () => {
  test("resolves members by outbound and subscription index, ignoring missing nodes", () => {
    const touch = response.touch;
    touch.connectedServer!.push({ id: 99, _type: "server", outbound: "media" });
    expect(
      groupMembers(touch, touch.connectedServer!, "media").map((r) => r.name),
    ).toEqual(["North", "West"]);
    expect(
      groupMembers(touch, touch.connectedServer!, "proxy").map((r) => r.name),
    ).toEqual(["East"]);
    expect(groupMembers(touch, touch.connectedServer!, "empty")).toEqual([]);
  });
  test("combines source, name/address/protocol search, ignoring group membership", () => {
    const model = getModel();
    for (const [query, names] of [
      [" NoRtH ", ["North"]],
      ["west.example", ["West"]],
      ["VLESS", ["West", "East"]],
      ["missing", []],
    ] as const) {
      model.query.value = query;
      expect(model.listed.value.map((r) => r.name)).toEqual(names);
      expect(model.members.value.map((r) => r.name)).toEqual(["North", "West"]);
    }
    model.query.value = "vless";
    model.source.value = response.touch.subscriptions[1].address;
    expect(model.listed.value.map((r) => r.name)).toEqual(["East"]);
    model.source.value = "local";
    model.query.value = "";
    expect(model.listed.value.map((r) => r.name)).toEqual(["North", "South"]);
  });
  test("remembers the source, keeps it until the subscriptions load and drops it once its subscription is gone", async () => {
    const feed = response.touch.subscriptions[1].address;
    getModel().source.value = feed;
    await nextTick();
    expect(localStorage.getItem("proxiesSource")).toBe(feed);
    wrapper.unmount();
    let respond = () => {};
    api.getTouch.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          respond = () => resolve(structuredClone(response));
        }),
    );
    wrapper = mountModel();
    const model = getModel();
    const loaded = model.sync();
    await nextTick();
    expect(model.sources.value.map((s) => s.value)).toEqual(["all", "local"]);
    expect(model.source.value).toBe(feed);
    respond();
    await loaded;
    await nextTick();
    expect(model.source.value).toBe(feed);
    expect(model.listed.value.map((r) => r.name)).toEqual(["East"]);
    response.touch.subscriptions.pop();
    response.touch.connectedServer = [];
    await model.sync();
    await nextTick();
    expect(model.source.value).toBe("all");
    expect(localStorage.getItem("proxiesSource")).toBe("all");
  });
  test("looks membership up per row and hands a row the same groups array each time", () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, south, west, east] = model.rows.value;
    expect([north, south, west, east].map(model.isMember)).toEqual([
      true,
      false,
      true,
      false,
    ]);
    expect(model.memberGroups(north)).toEqual(["media"]);
    expect(model.memberGroups(north)).toBe(model.memberGroups(north));
    expect(model.memberGroups(south)).toEqual(["other"]);
    expect(model.memberGroups(east)).toEqual(["proxy"]);
  });
  test("setMembership changes one row and leaves the other members and groups alone", async () => {
    const model = getModel();
    await model.setMembership(model.rows.value[1], "media", true);
    expect(model.members.value.map((r) => r.name)).toEqual([
      "North",
      "West",
      "South",
    ]);
    expect(
      groupMembers(
        model.nodes.touch.value,
        model.store.connectedServer,
        "other",
      ).map((r) => r.name),
    ).toEqual(["South"]);
    await model.setMembership(model.rows.value[0], "media", false);
    expect(model.members.value.map((r) => r.name)).toEqual(["West", "South"]);
  });
  test("adds a node to the group picked from the menu and removes it from one it is in", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const north = model.rows.value[0];
    const east = model.rows.value[3];
    expect(model.memberGroups(north)).toEqual(["media"]);
    expect(model.memberGroups(east)).toEqual(["proxy"]);
    await model.nodeAction(north, "addToGroup", "other");
    expect(model.memberGroups(north)).toEqual(["media", "other"]);
    expect(model.members.value.map((r) => r.name)).toEqual(["North", "West"]);
    await model.nodeAction(east, "addToGroup", "other");
    expect(model.memberGroups(east)).toEqual(["proxy", "other"]);
    expect(model.memberGroups(north)).toEqual(["media", "other"]);
    await model.nodeAction(north, "removeFromGroup", "media");
    expect(model.memberGroups(north)).toEqual(["other"]);
    expect(model.members.value.map((r) => r.name)).toEqual(["West"]);
    // a group the node is already in, or one it is not in, changes nothing
    await model.nodeAction(north, "addToGroup", "other");
    await model.nodeAction(north, "removeFromGroup", "proxy");
    expect(api.putOutboundConnections).toHaveBeenCalledTimes(3);
  });
  test("observatory ignores dead and nonmember probes", async () => {
    const model = getModel();
    const status = (
      which: Which,
      alive: boolean,
      delay: number,
    ): OutboundStatus => ({
      which,
      alive,
      delay,
      outbound_tag: "media",
      last_seen_time: 0,
      last_try_time: 0,
    });
    model.store.observatory.media = [
      status({ id: 2, _type: "server" }, true, 1),
      status({ id: 1, _type: "server" }, false, 2),
      status({ id: 1, _type: "subscriptionServer", sub: 0 }, true, 50),
    ];
    expect(model.inUse("media")?.name).toBe("West");
    model.store.observatory.media[1] = status(
      { id: 1, _type: "server" },
      true,
      20,
    );
    expect(model.inUse("media")?.name).toBe("North");
    expect(model.inUse("other")).toBeNull();
  });
  test("lists the selected nodes' groups in the app bar's order and nothing when none is selected", () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, south, west, east] = model.rows.value;
    expect(model.removableGroups.value).toEqual([]);
    model.selectRow(north, true);
    expect(model.removableGroups.value).toEqual(["media"]);
    model.selectRow(west, true);
    expect(model.removableGroups.value).toEqual(["media"]);
    model.selectRow(south, true);
    model.selectRow(east, true);
    expect(model.removableGroups.value).toEqual(["proxy", "media", "other"]);
    model.selectRow(north, false);
    model.selectRow(west, false);
    model.selectRow(south, false);
    expect(model.removableGroups.value).toEqual(["proxy"]);
    model.selectRow(east, false);
    expect(model.removableGroups.value).toEqual([]);
  });
  test("leaving the group in view clears the batch selection", async () => {
    const model = getModel();
    model.selectAll(true);
    expect(model.selected.value).toHaveLength(4);
    model.store.outboundName = "other";
    await nextTick();
    expect(model.selected.value).toEqual([]);
  });
  test("batch add and remove each issue one full member update and preserve unselected members", async () => {
    const model = getModel();
    model.source.value = "local";
    model.selectAll(true);
    await model.batchMembership(true);
    expect(api.putOutboundConnections).toHaveBeenCalledTimes(1);
    expect(model.members.value.map((r) => r.name)).toEqual([
      "North",
      "West",
      "South",
    ]);
    await model.batchMembership(false);
    expect(api.putOutboundConnections).toHaveBeenCalledTimes(2);
    expect(model.members.value.map((r) => r.name)).toEqual(["West"]);
    expect(
      groupMembers(
        model.nodes.touch.value,
        model.store.connectedServer,
        "other",
      ).map((r) => r.name),
    ).toEqual(["South"]);
  });
  test("tests only listed rows using the global probe policy, exposing pending and returned latency", async () => {
    const model = getModel();
    model.source.value = response.touch.subscriptions[0].address;
    model.query.value = "West";
    const pending = model.testListed();
    expect(model.testing.value).toBe(true);
    expect(Number.parseFloat(model.listed.value[0].pingLatency)).toBeNaN();
    await pending;
    expect(api.getNodeLatency).toHaveBeenCalledWith(
      [{ id: 1, _type: "subscriptionServer", sub: 0 }],
      expect.any(AbortSignal),
    );
    expect(model.listed.value[0].pingLatency).toBe("20ms");
    expect(model.testing.value).toBe(false);
  });
  test("sorts listed nodes by latency, keeping untested and failed ones last, and remembers the order", async () => {
    const model = getModel();
    const [north, south, west, east] = model.rows.value;
    north.pingLatency = "300ms";
    south.pingLatency = "TIMEOUT";
    west.pingLatency = "40ms";
    east.pingLatency = "";
    const names = () => model.listed.value.map((r) => r.name);
    expect(names()).toEqual(["North", "South", "West", "East"]);
    model.sort.value = "asc";
    expect(names()).toEqual(["West", "North", "South", "East"]);
    model.sort.value = "desc";
    expect(names()).toEqual(["North", "West", "South", "East"]);
    await nextTick();
    expect(localStorage.getItem("proxiesSort")).toBe("desc");
    wrapper.unmount();
    wrapper = mountModel();
    expect(getModel().sort.value).toBe("desc");
  });
  test("selects the listed nodes whose last test failed, replacing the selection", () => {
    const model = getModel();
    const [north, south, west, east] = model.rows.value;
    north.pingLatency = "TIMEOUT";
    south.pingLatency = "30ms";
    west.pingLatency = "PROXY ERROR";
    east.pingLatency = "";
    model.selectRow(south, true);
    model.selectFailed();
    expect(model.selected.value.map((r) => r.name)).toEqual(["North", "West"]);
    model.source.value = "local";
    model.selectFailed();
    expect(model.selected.value.map((r) => r.name)).toEqual(["North"]);
    expect(model.canDelete.value).toBe(true);
    north.pingLatency = "testing…";
    expect(model.failed.value).toEqual([]);
  });
  test("reports a draft speed per node without touching latency", async () => {
    const model = getModel();
    model.source.value = response.touch.subscriptions[0].address;
    model.query.value = "West";
    api.getHttpSpeed.mockResolvedValue({
      whiches: [
        { id: 1, _type: "subscriptionServer", sub: 0, speed: "12.4 Mbit/s" },
      ],
    });
    await model.nodeAction(model.listed.value[0], "speed");
    expect(api.getHttpSpeed).toHaveBeenCalledWith([
      { id: 1, _type: "subscriptionServer", sub: 0 },
    ]);
    expect(noticeState.current?.kind).toBe("info");
    expect(noticeState.current?.text).toContain("12.4 Mbit/s");
    expect(model.listed.value[0].pingLatency).toBe("");
    expect(model.listed.value[0].speed).toBe("12.4 Mbit/s");
  });
  test("exports the selected nodes to the clipboard or to a timestamped TXT file", async () => {
    const model = getModel();
    api.getSharingAddress.mockResolvedValue({
      sharingAddress: "vmess://north",
    });
    model.selectRow(model.rows.value[0], true);
    await model.exportSelected("file");
    expect(api.getSharingAddress).toHaveBeenCalledWith({
      _type: "server",
      id: 1,
    });
    expect(lib.saveText).toHaveBeenCalledWith(
      expect.stringMatching(
        /^export-\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}\.txt$/,
      ),
      "vmess://north",
    );
    expect(lib.copyText).not.toHaveBeenCalled();
    await model.exportSelected();
    expect(lib.copyText).toHaveBeenCalledWith("vmess://north");
    // nothing shareable: neither destination is written
    api.getSharingAddress.mockResolvedValue({ sharingAddress: "" });
    await model.exportSelected("file");
    expect(lib.saveText).toHaveBeenCalledTimes(1);
  });
  test("drops hidden batch selection so a later delete cannot affect filtered-out rows", async () => {
    const model = getModel();
    model.selectAll(true);
    model.source.value = "local";
    await nextTick();
    expect(model.selected.value.map((r) => r.name)).toEqual(["North", "South"]);
    expect(model.canDelete.value).toBe(true);
    model.query.value = "South";
    await nextTick();
    model.query.value = "";
    expect(model.selected.value.map((r) => r.name)).toEqual(["South"]);
    expect(model.allSelected.value).toBe(false);
  });
});

describe("cross-group batch membership", () => {
  const groupNames = (model: ReturnType<typeof useProxies>, group: string) =>
    groupMembers(
      model.nodes.touch.value,
      model.store.connectedServer,
      group,
    ).map((r) => r.name);
  const lastCall = () =>
    api.putOutboundConnections.mock.calls.at(-1)![0] as {
      outbound: string;
      touches: Which[];
    };

  test("removes selected members from one group and leaves other groups and unselected members untouched", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, south] = model.rows.value;
    model.selectRow(north, true);
    model.selectRow(south, true);
    expect(model.removableGroups.value).toEqual(["media", "other"]);

    await model.batchMembership(false, "media");
    expect(lastCall().outbound).toBe("media");
    expect(lastCall().touches.map(whichKey)).toEqual([
      "subscriptionServer|1|0",
    ]);
    expect(groupNames(model, "media")).toEqual(["West"]);
    expect(groupNames(model, "other")).toEqual(["South"]);
    expect(groupNames(model, "proxy")).toEqual(["East"]);
    expect(model.removableGroups.value).toEqual(["other"]);

    await model.batchMembership(false, "other");
    expect(groupNames(model, "other")).toEqual([]);
    expect(groupNames(model, "media")).toEqual(["West"]);
    expect(model.removableGroups.value).toEqual([]);
    expect(api.putOutboundConnections).toHaveBeenCalledTimes(2);
  });

  test("removing a node in several groups touches only that group and adding a third keeps the rest", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, south] = model.rows.value;
    await model.setMembership(north, "other", true);
    expect(model.memberGroups(north)).toEqual(["media", "other"]);

    model.selectRow(north, true);
    await model.batchMembership(false, "media");
    expect(model.memberGroups(north)).toEqual(["other"]);
    expect(groupNames(model, "media")).toEqual(["West"]);
    expect(groupNames(model, "other")).toEqual(["South", "North"]);

    model.selectRow(north, false);
    model.selectRow(south, true);
    await model.batchMembership(false, "other");
    expect(model.memberGroups(north)).toEqual(["other"]);
    expect(model.memberGroups(south)).toEqual([]);
    expect(groupNames(model, "other")).toEqual(["North"]);

    await model.setMembership(north, "proxy", true);
    await model.setMembership(north, "media", true);
    expect(model.memberGroups(north)).toEqual(["proxy", "media", "other"]);
  });

  test("mixed add skips existing members, appends new ones and keeps their other groups", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, south] = model.rows.value;
    model.selectRow(north, true);
    model.selectRow(south, true);
    await model.batchMembership(true, "media");
    expect(lastCall().outbound).toBe("media");
    expect(lastCall().touches.map(whichKey)).toEqual([
      "server|1|",
      "subscriptionServer|1|0",
      "server|2|",
    ]);
    expect(groupNames(model, "media")).toEqual(["North", "West", "South"]);
    expect(groupNames(model, "other")).toEqual(["South"]);
    expect(groupNames(model, "proxy")).toEqual(["East"]);
    expect(model.memberGroups(south)).toEqual(["media", "other"]);
  });

  test("selecting only ungrouped nodes or nothing hides remove groups and issues no PUT", async () => {
    const model = getModel();
    response.touch.servers.push({
      ...response.touch.servers[0],
      id: 3,
      name: "Plain",
      address: "plain.example:443",
    });
    await model.sync();
    model.store.outbounds = ["proxy", "media", "other"];
    const plain = model.rows.value.find((r) => r.name === "Plain")!;
    model.selectRow(plain, true);
    expect(model.removableGroups.value).toEqual([]);
    await model.batchMembership(false, "media");
    expect(api.putOutboundConnections).not.toHaveBeenCalled();

    model.selectRow(plain, false);
    await model.batchMembership(true, "media");
    await model.batchMembership(false, "media");
    expect(api.putOutboundConnections).not.toHaveBeenCalled();
  });

  test("adding all-selected already-member nodes or removing from a group none belongs to issues no PUT", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, west] = [model.rows.value[0], model.rows.value[2]];
    model.selectRow(north, true);
    model.selectRow(west, true);
    await model.batchMembership(true, "media");
    await model.batchMembership(false, "proxy");
    expect(api.putOutboundConnections).not.toHaveBeenCalled();

    // a stale selection after the menu opened must not PUT either
    model.selectRow(north, false);
    model.selectRow(west, false);
    model.selectRow(model.rows.value[1], true);
    await model.batchMembership(false, "media");
    expect(api.putOutboundConnections).not.toHaveBeenCalled();

    await model.batchMembership(true, "proxy");
    expect(api.putOutboundConnections).toHaveBeenCalledTimes(1);
  });

  test("batch removal acts only on the listed selection after a search filter", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    model.selectAll(true);
    model.query.value = "North";
    expect(model.selected.value.map((r) => r.name)).toEqual(["North"]);
    await model.batchMembership(false, "media");
    expect(lastCall().touches.map(whichKey)).toEqual([
      "subscriptionServer|1|0",
    ]);
    expect(groupNames(model, "media")).toEqual(["West"]);
    expect(groupNames(model, "other")).toEqual(["South"]);
  });

  test("same numeric ids in local and subscription rows stay distinct during batch removal", async () => {
    const model = getModel();
    response.touch.connectedServer = [
      { id: 1, _type: "server", outbound: "media" },
      { id: 1, _type: "subscriptionServer", sub: 0, outbound: "media" },
      { id: 1, _type: "subscriptionServer", sub: 1, outbound: "media" },
    ];
    await model.sync();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, west, east] = [
      model.rows.value[0],
      model.rows.value[2],
      model.rows.value[3],
    ];
    expect(whichKey(whichOf(north))).not.toBe(whichKey(whichOf(west)));
    expect(whichKey(whichOf(west))).not.toBe(whichKey(whichOf(east)));
    expect(sameWhich(whichOf(west), whichOf(east))).toBe(false);

    model.selectRow(east, true);
    await model.batchMembership(false, "media");
    expect(lastCall().touches.map(whichKey)).toEqual([
      "server|1|",
      "subscriptionServer|1|0",
    ]);
    expect(groupNames(model, "media")).toEqual(["North", "West"]);
  });

  test("identical local nodes have distinct rowKey and batch acts only on the selected twin", async () => {
    const model = getModel();
    const base = response.touch.servers[0];
    response.touch.servers.push(
      { ...base, id: 3, name: "Twin", address: "twin.example:443" },
      { ...base, id: 4, name: "Twin", address: "twin.example:443" },
    );
    response.touch.connectedServer = [
      { id: 3, _type: "server", outbound: "media" },
      { id: 4, _type: "server", outbound: "media" },
    ];
    await model.sync();
    model.store.outbounds = ["proxy", "media", "other"];
    const twins = model.rows.value.filter((r) => r.name === "Twin");
    expect(twins).toHaveLength(2);
    expect(rowKey(twins[0])).not.toBe(rowKey(twins[1]));
    model.selectRow(twins[0], true);
    expect(model.selected.value.filter((r) => r.name === "Twin")).toEqual([
      twins[0],
    ]);
    await model.batchMembership(false, "media");
    expect(lastCall().outbound).toBe("media");
    expect(lastCall().touches.map(whichKey)).toEqual(["server|4|"]);
    expect(
      groupMembers(
        model.nodes.touch.value,
        model.store.connectedServer,
        "media",
      ).map((r) => r.id),
    ).toEqual([4]);
  });

  test("a rejected batch request clears busy, keeps the selection and shows the error", async () => {
    const model = getModel();
    closeAllNotices();
    model.store.outbounds = ["proxy", "media", "other"];
    const north = model.rows.value[0];
    model.selectRow(north, true);
    api.putOutboundConnections.mockRejectedValueOnce(
      new Error('outbound group "media" is used by RoutingA rules'),
    );
    await model.batchMembership(false, "media");
    expect(model.busy.value).toBe(false);
    expect(noticeState.current?.kind).toBe("warning");
    expect(noticeState.current?.text).toContain("RoutingA");
    expect(model.selected.value.map((r) => r.name)).toEqual(["North"]);
    expect(groupNames(model, "media")).toEqual(["North", "West"]);
  });

  test("a second batch action while one is in flight is ignored", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const north = model.rows.value[0];
    model.selectRow(north, true);
    let release = () => {};
    api.putOutboundConnections.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          release = () => resolve(structuredClone(response));
        }),
    );
    const first = model.batchMembership(false, "media");
    expect(model.busy.value).toBe(true);
    await model.batchMembership(false, "media");
    expect(api.putOutboundConnections).toHaveBeenCalledTimes(1);
    release();
    await first;
    expect(model.busy.value).toBe(false);
  });

  test("a failed-only selection batches just the failed listed nodes", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    const [north, south, west, east] = model.rows.value;
    north.pingLatency = "TIMEOUT";
    south.pingLatency = "20ms";
    west.pingLatency = "TIMEOUT";
    east.pingLatency = "TIMEOUT";
    model.selectFailed();
    expect(model.selected.value.map((r) => r.name)).toEqual([
      "North",
      "West",
      "East",
    ]);
    expect(model.removableGroups.value).toEqual(["proxy", "media"]);
    await model.batchMembership(false, "media");
    expect(lastCall().outbound).toBe("media");
    expect(lastCall().touches).toEqual([]);
    expect(groupNames(model, "media")).toEqual([]);
    expect(groupNames(model, "proxy")).toEqual(["East"]);
    expect(groupNames(model, "other")).toEqual(["South"]);
  });

  test("groups not in the app bar are ignored by the batch menu", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    response.touch.connectedServer!.push({
      id: 1,
      _type: "subscriptionServer",
      sub: 1,
      outbound: "ghost",
    });
    await model.sync();
    const east = model.rows.value[3];
    expect(model.memberGroups(east)).toEqual(["proxy"]);
    model.selectRow(east, true);
    expect(model.removableGroups.value).toEqual(["proxy"]);
  });

  test("removing the pinned member drops the in-use mark without leaving a stale row", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "media", "other"];
    response.touch.connectedServer![0] = {
      ...response.touch.connectedServer![0],
      selected: true,
    };
    await model.sync();
    const north = model.rows.value[0];
    expect(model.preferred.value?.name).toBe("North");
    model.selectRow(north, true);
    await model.batchMembership(false, "media");
    expect(model.preferred.value).toBeNull();
    expect(model.inUse("media")).toBeNull();
    expect(model.memberGroups(north)).toEqual([]);
    expect(groupNames(model, "media")).toEqual(["West"]);
  });

  test("group names are matched exactly in the app bar order", async () => {
    const model = getModel();
    model.store.outbounds = ["proxy", "MiXeD", "media"];
    response.touch.connectedServer!.push({
      id: 2,
      _type: "server",
      outbound: "MiXeD",
    });
    await model.sync();
    model.selectRow(model.rows.value[1], true);
    expect(model.removableGroups.value).toEqual(["MiXeD"]);
    await model.batchMembership(false, "MiXeD");
    expect(lastCall().outbound).toBe("MiXeD");
    expect(groupNames(model, "other")).toEqual(["South"]);
    expect(groupNames(model, "miXed")).toEqual([]);
  });
});
