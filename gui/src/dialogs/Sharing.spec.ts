// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { flushPromises, type VueWrapper } from "@vue/test-utils";
import en from "@/locales/en";
import { mountWithApp } from "@/test/mount";
import Sharing from "./Sharing.vue";

const qrcode = vi.hoisted(() => ({ toCanvas: vi.fn() }));
vi.mock("qrcode", () => ({ default: qrcode }));

type Render = (
  canvas: HTMLCanvasElement,
  text: string,
  options: { errorCorrectionLevel?: string; width?: number },
  callback: (error?: Error | null) => void,
) => void;

const renderFitting: Render = (_canvas, text, options, callback) => {
  const limit =
    options.errorCorrectionLevel === "H"
      ? 1273
      : options.errorCorrectionLevel === "M"
        ? 1800
        : 2953;
  callback(
    text.length <= limit
      ? null
      : new Error("The amount of data is too big to be stored in a QR Code"),
  );
};

let wrapper: VueWrapper;
beforeEach(() => {
  qrcode.toCanvas.mockReset();
  qrcode.toCanvas.mockImplementation(renderFitting);
});
afterEach(() => wrapper?.unmount());

test("falls back to a lower error correction level when the link is too long for H", async () => {
  const link = "vless://uuid@node.example.test:443?pbk=" + "a".repeat(1600);
  wrapper = mountWithApp(Sharing, {
    props: { title: "Share Server", link, name: "Node", type: "server" },
  });
  await flushPromises();
  expect(qrcode.toCanvas.mock.calls.map((call) => call[2])).toEqual([
    { errorCorrectionLevel: "H", width: 240 },
    { errorCorrectionLevel: "M", width: 240 },
  ]);
  expect(wrapper.find("canvas").exists()).toBe(true);
  expect(wrapper.text()).not.toContain(en.sharing.qrTooLong);
});

test("explains that a link too long for any QR level can still be copied", async () => {
  const link = "vless://uuid@node.example.test:443?pbk=" + "a".repeat(3000);
  wrapper = mountWithApp(Sharing, {
    props: { title: "Share Server", link, name: "Node", type: "server" },
  });
  await flushPromises();
  expect(qrcode.toCanvas.mock.calls.map((call) => call[2])).toEqual([
    { errorCorrectionLevel: "H", width: 240 },
    { errorCorrectionLevel: "M", width: 240 },
    { errorCorrectionLevel: "L", width: 240 },
  ]);
  const alert = wrapper.get('[role="alert"]');
  expect(alert.text()).toContain(en.sharing.qrTooLong);
  expect(wrapper.find("canvas").exists()).toBe(false);
});
