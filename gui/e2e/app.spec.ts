import { test, expect, type Page } from "@playwright/test";
import QRCode from "qrcode";

// A REALITY link carrying both fields this fork and upstream added: the
// REALITY ML-DSA-65 verify key (pqv) and the VLESS encryption parameter.
// The address is deliberately unreachable; the tests read what the
// interface keeps, not whether the tunnel connects.
const nodeLink =
  "vless://b831381d-6324-4d53-ad4f-8cda48b30811@127.0.0.1:1" +
  "?type=tcp&security=reality&sni=example.com&pbk=public-key&sid=0123" +
  "&fp=chrome&pqv=verify-key&encryption=mlkem.testonly#e2e-node";

async function openDestination(page: Page, label: string) {
  await page.locator(".drawer__item").filter({ hasText: label }).click();
  await expect(page.locator(".page__title")).toHaveText(label);
}

/** The menu button of the node card named `name`. */
function nodeCard(page: Page, name: string) {
  return page.locator(".node-card").filter({ hasText: name });
}

test("imports a VLESS link and keeps encryption and pqv", async ({ page }) => {
  await page.goto("/");
  await openDestination(page, "Proxies");

  await page.getByRole("button", { name: "Import" }).first().click();
  const importDialog = page.locator(".v-dialog");
  await expect(importDialog).toBeVisible();
  await importDialog
    .getByRole("textbox", { name: "One server link per line:" })
    .fill(nodeLink);
  await importDialog.getByRole("button", { name: "Import" }).click();

  const card = nodeCard(page, "e2e-node");
  await expect(card).toBeVisible();

  // The share link is the round trip: the fields must survive import and
  // the generated link, or another client builds a tunnel this one cannot
  // read.
  await card.getByRole("button", { name: "Operations" }).click();
  await page.getByText("Share", { exact: true }).click();
  const shareDialog = page.locator(".v-dialog");
  const link = shareDialog.locator("input");
  await expect(link).toHaveValue(/encryption=mlkem\.testonly/);
  await expect(link).toHaveValue(/pqv=verify-key/);
  await shareDialog.getByRole("button", { name: "Confirm" }).click();

  // The editor shows what was stored, not only what the link said.
  await card.getByRole("button", { name: "Operations" }).click();
  await page.getByText("Modify", { exact: true }).click();
  const editor = page.locator(".v-dialog");
  await expect(
    editor.getByLabel("Encryption (encryption)"),
  ).toHaveValue("mlkem.testonly");
  await expect(
    editor.getByLabel("ML-DSA-65 Verify Key (pqv)"),
  ).toHaveValue("verify-key");
  await editor.getByRole("button", { name: "Cancel" }).click();

  // A reload reads the node back from the database.
  await page.reload();
  await openDestination(page, "Proxies");
  await expect(nodeCard(page, "e2e-node")).toBeVisible();
});

test("imports a server from a QR code image", async ({ page }) => {
  const link =
    "vless://b831381d-6324-4d53-ad4f-8cda48b30812@127.0.0.1:2" +
    "?type=tcp#e2e-qr-node";
  const dataUrl = await QRCode.toDataURL(link, { margin: 1, width: 320 });
  const buffer = Buffer.from(dataUrl.slice(dataUrl.indexOf(",") + 1), "base64");

  await page.goto("/");
  await openDestination(page, "Proxies");
  await page.getByRole("button", { name: "Import" }).first().click();
  const importDialog = page.locator(".v-dialog");
  await expect(importDialog).toBeVisible();
  await importDialog.locator('input[type="file"]').setInputFiles({
    name: "e2e-qr-node.png",
    mimeType: "image/png",
    buffer,
  });

  // The dialog decodes the image and imports it without a second click.
  await expect(nodeCard(page, "e2e-qr-node")).toBeVisible();
});

test("DNS fallback mode shows risk help and persists", async ({ page }) => {
  await page.goto("/");
  await openDestination(page, "Settings");
  await page.getByText("DNS Settings", { exact: true }).first().click();

  let dialog = page.locator(".v-dialog");
  await expect(dialog).toBeVisible();
  const fallback = dialog.getByTestId("dns-fallback-mode");
  await expect(fallback).toBeVisible();
  await expect(dialog.getByTestId("dns-fallback-help")).toContainText(
    "System DNS is queried first",
  );

  await fallback.click();
  await page.getByRole("option", { name: "System DNS only" }).click();
  await expect(dialog.getByTestId("dns-fallback-help")).toContainText(
    "Only system DNS and the direct upstreams you configure are used",
  );

  await dialog.getByTestId("dns-fallback-info").hover();
  await expect(page.getByTestId("dns-fallback-risks")).toContainText(
    "no third-party public DNS is ever contacted",
  );

  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByText("DNS settings saved and applied")).toBeVisible();

  await page.getByText("DNS Settings", { exact: true }).first().click();
  dialog = page.locator(".v-dialog");
  await expect(dialog.getByTestId("dns-fallback-mode")).toContainText(
    "System DNS only",
  );
});

test("every destination renders", async ({ page }) => {
  await page.goto("/");
  for (const label of [
    "Proxies",
    "Subscriptions",
    "Settings",
    "Logs",
    "Documentation",
    "Dashboard",
  ]) {
    await openDestination(page, label);
  }
  // The docs article is compiled at build time and inserted with v-html;
  // an empty body would mean the CSP or the Markdown transform dropped it.
  await openDestination(page, "Documentation");
  await expect(page.locator(".docs__body h1").first()).toBeVisible();
});
