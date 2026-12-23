// @vitest-environment happy-dom
import { afterEach, expect, test } from "vitest";
import { enableAutoUnmount, flushPromises } from "@vue/test-utils";
import { mountWithApp } from "@/test/mount";
import en from "@/locales/en";
import RoutingReference from "./RoutingReference.vue";

enableAutoUnmount(afterEach);

test("offers an anchored regexp example for a domain and its subdomains", async () => {
  const wrapper = mountWithApp(RoutingReference);
  const title = wrapper
    .findAll(".v-expansion-panel-title")
    .find((item) => item.text() === en.routingA.reference.domain.title);
  expect(title).toBeDefined();
  await title!.trigger("click");
  await flushPromises();

  const description = wrapper
    .findAll(".v-expansion-panel-text p")
    .map((item) => item.text())
    .find((text) => text.includes("(^|\\.)example\\.com$"));
  expect(description).toContain("Separate lines are checked in order");

  const examples = wrapper
    .findAll("pre.routing-code")
    .map((item) => item.text());
  const example = examples.find((line) => line.startsWith("domain(regexp:"));
  expect(example).toBeDefined();
  const pattern = /regexp: '([^']+)'/.exec(example!)![1];
  const regexp = new RegExp(pattern);
  expect(regexp.test("example.net")).toBe(true);
  expect(regexp.test("www.example.net")).toBe(true);
  expect(regexp.test("notexample.net")).toBe(false);
  expect(regexp.test("example.net.other.test")).toBe(false);
});

test("offers an attribute category example and explains the picker", async () => {
  const wrapper = mountWithApp(RoutingReference);
  const title = wrapper
    .findAll(".v-expansion-panel-title")
    .find((item) => item.text() === en.routingA.reference.domain.title);
  await title!.trigger("click");
  await flushPromises();
  const description = wrapper
    .findAll(".v-expansion-panel-text p")
    .map((item) => item.text())
    .find((text) => text.includes("category picker"));
  expect(description).toContain("@attribute");
  expect(description).toContain("requires every listed attribute");
  const examples = wrapper
    .findAll("pre.routing-code")
    .map((item) => item.text());
  expect(examples).toContain("domain(geosite:apple@cn) -> direct");
});
