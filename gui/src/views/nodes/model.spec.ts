// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { effectScope, type EffectScope } from "vue";
import "@/plugins/dayjs";

const api = vi.hoisted(() => ({
  getTouch: vi.fn(),
  getNodeLatency: vi.fn(),
  putOutboundConnections: vi.fn(),
}));
vi.mock("@/api", () => api);

import {
  compareLatency,
  filterRows,
  latencyFailed,
  rowKey,
  useNodes,
  type Row,
} from "./model";
import { useAppStore } from "@/stores/app";

function row(id: number, pingLatency = ""): Row {
  return {
    id,
    _type: "server",
    name: "Tokyo",
    address: "node.example:443",
    net: "WS",
    pingLatency,
  };
}

let scope: EffectScope;
function createNodes() {
  const nodes = scope.run(useNodes)!;
  nodes.touch.value = {
    servers: [row(1), row(2)],
    subscriptions: [
      {
        id: 1,
        _type: "subscription",
        host: "example",
        address: "https://example/sub",
        status: "2026-09-19",
        info: "",
        autoSelect: false,
        servers: [{ ...row(1), _type: "subscriptionServer", sub: 0 }],
      },
    ],
    connectedServer: [],
  };
  return nodes;
}
beforeEach(() => {
  vi.resetAllMocks();
  localStorage.clear();
  setActivePinia(createPinia());
  scope = effectScope();
});
afterEach(() => scope.stop());

describe("latency testing", () => {
  test("testAll uses the supplied rows and the global probe policy", async () => {
    const request = api.getNodeLatency;
    const nodes = createNodes();
    request.mockResolvedValue({
      whiches: [
        { _type: "server", id: 2, pingLatency: "25ms" },
        { _type: "subscriptionServer", sub: 0, id: 1, pingLatency: "8ms" },
      ],
    });
    const untouched = nodes.touch.value.servers[0];
    const rows = [
      nodes.touch.value.servers[1],
      nodes.touch.value.subscriptions[0].servers[0],
    ];
    const pending = nodes.testAll(rows, "Testing");
    expect(rows.map((r) => r.pingLatency)).toEqual(["Testing", "Testing"]);
    expect(untouched.pingLatency).toBe("");
    expect(request).toHaveBeenCalledExactlyOnceWith(
      [
        { _type: "server", id: 2, sub: null },
        { _type: "subscriptionServer", id: 1, sub: 0 },
      ],
      expect.any(AbortSignal),
    );
    await pending;
    expect(rows.map((r) => r.pingLatency)).toEqual(["25ms", "8ms"]);
  });

  test("leaving the page aborts the HTTP check", async () => {
    const nodes = createNodes();
    const rows = nodes.touch.value.servers;
    api.getNodeLatency.mockImplementation(
      (_whiches, signal: AbortSignal) =>
        new Promise((_resolve, reject) =>
          signal.addEventListener("abort", () => reject(signal.reason)),
        ),
    );
    const pending = nodes.testAll(rows, "Testing");
    scope.stop();
    await pending;
    expect(rows.map((r) => r.pingLatency)).toEqual(["", ""]);
  });

  test("a partial HTTP result leaves the untested row at its previous latency", async () => {
    const nodes = createNodes();
    const rows = nodes.touch.value.servers;
    rows[1]!.pingLatency = "14ms";
    api.getNodeLatency.mockResolvedValue({
      whiches: [{ _type: "server", id: 1, pingLatency: "25ms" }],
    });
    await nodes.testAll(rows, "Testing");
    expect(rows.map((r) => r.pingLatency)).toEqual(["25ms", "14ms"]);
  });

  test("failed tests clear testing marks and propagate the error", async () => {
    const nodes = createNodes();
    const error = new Error("latency unavailable");
    api.getNodeLatency.mockRejectedValue(error);
    const rows = nodes.touch.value.servers;
    await expect(nodes.testAll(rows, "Testing")).rejects.toBe(error);
    expect(rows.map((r) => r.pingLatency)).toEqual(["", ""]);
  });
});

describe("a page that is gone", () => {
  test("its late touch response no longer reaches the store", () => {
    const nodes = createNodes();
    const store = useAppStore();
    const res = {
      code: "SUCCESS" as const,
      running: true,
      networkPaused: false,
      touch: {
        servers: [row(1)],
        subscriptions: [],
        connectedServer: [
          { id: 1, _type: "server" as const, outbound: "proxy" },
        ],
      },
    };
    scope.stop();
    nodes.apply(res);
    expect(store.connectedServer).toEqual([]);
    expect(nodes.touch.value.servers).toHaveLength(2);
    scope = effectScope();
  });
});

describe("responses that cross", () => {
  /** a touch response as the backend would send it at that moment */
  const touch = (connected: boolean) => ({
    code: "SUCCESS" as const,
    running: true,
    networkPaused: false,
    touch: {
      servers: [row(1), row(2)],
      subscriptions: [],
      connectedServer: connected
        ? [{ id: 2, _type: "server" as const, outbound: "proxy" }]
        : [],
    },
  });

  test("a reload issued before a mutation does not undo it when it lands last", async () => {
    const nodes = createNodes();
    // the socket reconnects and starts a reload...
    let releaseReload: (v: ReturnType<typeof touch>) => void = () => {};
    api.getTouch.mockReturnValue(
      new Promise((resolve) => {
        releaseReload = resolve;
      }),
    );
    // ...then the user adds a node to the group, which answers first
    api.putOutboundConnections.mockResolvedValue(touch(true));

    const reloading = nodes.sync();
    await nodes.toggleGroup(nodes.touch.value.servers[1], "proxy");
    expect(nodes.connectedRows.value.map((c) => c.row.id)).toEqual([2]);

    // the reload carries the membership from before the mutation
    releaseReload(touch(false));
    await reloading;

    expect(nodes.connectedRows.value.map((c) => c.row.id)).toEqual([2]);
  });

  test("a reload issued after a mutation still refreshes the view", async () => {
    const nodes = createNodes();
    api.putOutboundConnections.mockResolvedValue(touch(true));
    api.getTouch.mockResolvedValue(touch(false));

    await nodes.toggleGroup(nodes.touch.value.servers[1], "proxy");
    expect(nodes.connectedRows.value.map((c) => c.row.id)).toEqual([2]);

    await nodes.sync();
    expect(nodes.connectedRows.value).toEqual([]);
  });
});

describe("rowKey", () => {
  test("keeps identical local nodes distinct by id", () => {
    const first = { ...row(3), name: "Twin", address: "twin.example:443" };
    const second = { ...row(4), name: "Twin", address: "twin.example:443" };
    expect(rowKey(first)).not.toBe(rowKey(second));
  });

  test("keeps subscription node identity across reorder and reused ids", () => {
    const before = {
      ...row(1),
      _type: "subscriptionServer" as const,
      sub: 0,
      name: "Subscribed",
      address: "sub.example:443",
    };
    const after = { ...before, id: 7 };
    expect(rowKey(before)).toBe(rowKey(after));
    expect(rowKey(before)).not.toBe(rowKey({ ...before, sub: 1 }));
    expect(rowKey(before)).not.toBe(rowKey(row(1)));
  });
});

describe("filterRows", () => {
  test("matches name, address or transport without changing rows or their order", () => {
    const rows = [
      row(1),
      { ...row(2), name: "Berlin", address: "other.example:80", net: "grpc" },
    ];
    expect(filterRows(rows, "TOK")).toEqual([rows[0]]);
    expect(filterRows(rows, "NODE.EXAMPLE")).toEqual([rows[0]]);
    expect(filterRows(rows, "wS")).toEqual([rows[0]]);
    expect(filterRows(rows, "EXAMPLE")).toEqual(rows);
    expect(filterRows(rows, "missing")).toEqual([]);
    expect(filterRows(rows, "")).toBe(rows);
    expect(rows.map((r) => r.id)).toEqual([1, 2]);
  });
});

describe("latency order", () => {
  const latencies = [
    "120ms",
    "",
    "TIMEOUT",
    "35ms",
    "testing",
    "PROXY ERROR",
    "800ms",
  ];
  const rows = latencies.map((latency, i) => row(i + 1, latency));
  const sorted = (asc: boolean) =>
    [...rows]
      .sort((a, b) => compareLatency(a, b, asc))
      .map((r) => r.pingLatency);
  test("sorts measured rows both ways and keeps untested, testing and failed rows last in their order", () => {
    const rest = ["", "TIMEOUT", "testing", "PROXY ERROR"];
    expect(sorted(true)).toEqual(["35ms", "120ms", "800ms", ...rest]);
    expect(sorted(false)).toEqual(["800ms", "120ms", "35ms", ...rest]);
  });
  test("counts a finished test without a time as failed, not an untested or running one", () => {
    expect(
      rows.filter((r) => latencyFailed(r, "testing")).map((r) => r.pingLatency),
    ).toEqual(["TIMEOUT", "PROXY ERROR"]);
  });
});
