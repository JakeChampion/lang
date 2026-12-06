// Scripted regressions for web/app.html, the page that shows an app of
// std/android/ui on a canvas. `web/build.sh` writes web/apps/counter.wasm.

import { test, expect } from "@playwright/test";

// The texts that the app gives an accessibility service, which the page
// mirrors after each frame.
const spoken = "#spoken";

async function gotoCounter(page) {
  await page.goto("/app.html?app=counter");
  await expect(page.locator(spoken)).toContainText("0. times", { timeout: 30_000 });
}

// A tap on "Add one": its place on a window of 720 by 1280.
async function addOne(page) {
  const box = await page.locator("#screen").boundingBox();
  await page.mouse.click(box.x + (box.width * 455) / 720, box.y + (box.height * 833) / 1280);
}

test("a tap on the canvas is a tap in the app", async ({ page }) => {
  await gotoCounter(page);
  await addOne(page);
  await expect(page.locator(spoken)).toContainText("1. time");
  await addOne(page);
  await expect(page.locator(spoken)).toContainText("2. times");
});

test("the Theme button changes the colors of the frame", async ({ page }) => {
  await gotoCounter(page);
  const corner = () =>
    page.evaluate(() => {
      const c = document.getElementById("screen") as HTMLCanvasElement;
      return Array.from(c.getContext("2d").getImageData(0, 0, 1, 1).data).join(",");
    });
  const before = await corner();
  await page.click("#theme");
  await expect.poll(corner).not.toBe(before);
});

test("the back key closes the app, and Restart starts it again", async ({ page }) => {
  await gotoCounter(page);
  await addOne(page);
  await page.click("#back");
  await expect(page.locator("#closed")).toBeVisible();
  await page.click("#restart");
  await expect(page.locator("#closed")).toBeHidden();
  await expect(page.locator(spoken)).toContainText("0. times");
});

test("an unknown app gives a message", async ({ page }) => {
  await page.goto("/app.html?app=none");
  await expect(page.locator("#status")).toContainText("the app did not load");
});

// A tap on the text field of the todo app, at its place on the window.
async function tapField(page) {
  const box = await page.locator("#screen").boundingBox();
  await page.mouse.click(box.x + box.width * 0.35, box.y + box.height * 0.18);
  await expect(page.locator("#keys")).toBeFocused();
}

test("the keyboard of the page types into a text field of the app", async ({ page }) => {
  await page.goto("/app.html?app=todo");
  await expect(page.locator(spoken)).toContainText("Nothing to do", { timeout: 30_000 });
  await tapField(page);
  await page.keyboard.type("Water the fern");
  await page.keyboard.press("Enter");
  await expect(page.locator(spoken)).toContainText("1 of 1 left");
  // The action key hides the keyboard, as on a phone.
  await expect(page.locator("#keys")).not.toBeFocused();
  await tapField(page);
  await page.keyboard.type("Read");
  await page.keyboard.press("Enter");
  await expect(page.locator(spoken)).toContainText("Read, off");
  await expect(page.locator(spoken)).toContainText("2 of 2 left");
});
