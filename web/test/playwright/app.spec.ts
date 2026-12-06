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

// The page has two ways to run the app. "waits" is the command that stays
// up and waits for each event. "again" is the page of a browser that cannot
// make the command wait: it runs the command again for each frame.
for (const way of ["waits", "again"]) {
test.describe("the command " + way, () => {
test.beforeEach(async ({ page }) => {
  if (way === "again") {
    await page.addInitScript(() => {
      delete (WebAssembly as { Suspending?: unknown }).Suspending;
    });
  }
});

test("a tap on the canvas is a tap in the app", async ({ page }) => {
  await gotoCounter(page);
  await addOne(page);
  await expect(page.locator(spoken)).toContainText("1. time");
  await addOne(page);
  await expect(page.locator(spoken)).toContainText("2. times");
});

test("the command starts one time, or one time for each frame", async ({ page }) => {
  await page.addInitScript(() => {
    const instantiate = WebAssembly.instantiate;
    (window as { starts?: number }).starts = 0;
    WebAssembly.instantiate = function (...args: unknown[]) {
      (window as { starts?: number }).starts += 1;
      return instantiate.apply(WebAssembly, args);
    } as typeof WebAssembly.instantiate;
  });
  await gotoCounter(page);
  await addOne(page);
  await expect(page.locator(spoken)).toContainText("1. time");
  const starts = await page.evaluate(() => (window as { starts?: number }).starts);
  if (way === "waits") expect(starts).toBe(1);
  else expect(starts).toBeGreaterThan(1);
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

// A tap at x and y of the window of 360 by 640 dp.
async function tapAt(page, x: number, y: number) {
  const box = await page.locator("#screen").boundingBox();
  await page.mouse.click(box.x + (box.width * x) / 360, box.y + (box.height * y) / 640);
}

test("the page chooses an image for the app, and saves the file of the app", async ({ page }) => {
  await page.goto("/app.html?app=press");
  await expect(page.locator(spoken)).toContainText("Open an image", { timeout: 30_000 });
  const chooser = page.waitForEvent("filechooser");
  await tapAt(page, 95, 236);
  await (await chooser).setFiles("../../../examples/android/tune/icon.png");
  await expect(page.locator(spoken)).toContainText("icon.png");
  // Press encodes after two ticks with no change, which the page gives it.
  await expect(page.locator(spoken)).toContainText("JPEG: ", { timeout: 20_000 });
  const download = page.waitForEvent("download");
  await tapAt(page, 304, 607);
  expect((await download).suggestedFilename()).toBe("icon.jpg");
  await expect(page.locator(spoken)).toContainText("Saved icon.jpg");
});

test("the page plays the sound of the app, where the command waits", async ({ page }) => {
  // Counts the sources of Web Audio that start.
  await page.addInitScript(() => {
    const w = window as { sounds?: number };
    w.sounds = 0;
    const start = AudioBufferSourceNode.prototype.start;
    AudioBufferSourceNode.prototype.start = function (...args: number[]) {
      w.sounds += 1;
      return start.apply(this, args);
    };
  });
  await page.goto("/app.html?app=tune");
  // The player makes its three tunes for a device with no music.
  await expect(page.locator(spoken)).toContainText("3 songs", { timeout: 30_000 });
  await tapAt(page, 150, 194);
  if (way === "again") {
    await expect(page.locator("#status")).toContainText("cannot play the sound");
    return;
  }
  await expect(page.locator(spoken)).toContainText("Now playing, Morning Fern");
  await expect.poll(() => page.evaluate(() => (window as { sounds?: number }).sounds)).toBeGreaterThan(5);
});
});
}
