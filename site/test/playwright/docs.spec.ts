// Scripted regressions for the lang docs site. Asserts behaviour
// the build step doesn't catch: navigation, sidebar groups, the
// embedded playground iframe loading, stdlib pages reachable.

import { test, expect } from "@playwright/test";

test("home page renders the hero + landing card grid", async ({ page }) => {
  await page.goto("./");
  await expect(page.locator("h1")).toContainText("Fern");
  // The card grid uses Starlight's Card component — asserting on
  // the "Get started" CTA is more robust than poking at the card
  // wrapper class which changes between Starlight versions.
  await expect(
    page.getByRole("link", { name: /Get started/i }),
  ).toBeVisible();
});

test("tutorial sidebar group lists the install page", async ({ page }) => {
  await page.goto("tutorial/install/");
  await expect(page.locator("h1")).toContainText("Install");
  const sidebar = page.locator("nav, aside").first();
  await expect(sidebar.getByText("Install", { exact: true })).toBeVisible();
  await expect(sidebar.getByText("First steps", { exact: true })).toBeVisible();
});

test("HTTP guide sidebar group lists its pages in order", async ({ page }) => {
  await page.goto("http/");
  await expect(page.locator("h1")).toContainText("HTTP in Fern");
  const sidebar = page.locator("nav, aside").first();
  await expect(sidebar.getByText("Your first server", { exact: true })).toBeVisible();
  await expect(sidebar.getByText("Testing HTTP code", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Routing and middleware" }).first().click();
  await expect(page.locator("main")).toContainText("router.new[P]()");
});

test("reference > tooling page describes the language server", async ({ page }) => {
  await page.goto("reference/tooling/");
  await expect(page.locator("main")).toContainText("fern -lsp");
  await expect(page.locator("main")).toContainText("textDocument/formatting");
});

test("stdlib index links to at least one auto-generated module", async ({
  page,
}) => {
  await page.goto("stdlib/");
  const sidebar = page.locator("nav, aside").first();
  await expect(sidebar).toContainText(/string/i);
  await expect(sidebar).toContainText(/json/i);
});

test("stdlib string page renders its first public function", async ({ page }) => {
  await page.goto("stdlib/string/");
  // is_empty is the first decl in std/string.fern.md.
  await expect(page.locator("main")).toContainText("is_empty");
  await expect(page.locator("main")).toContainText("pub function");
});

test("embedded playground iframe loads on the first-steps tutorial", async ({
  page,
}) => {
  await page.goto("tutorial/first-steps/");
  // The <FernPlayground> Astro component renders <figure class="fern-playground">
  // wrapping an iframe pointing at /playground/?embed=1...#src=…
  const figure = page.locator("figure.fern-playground").first();
  await expect(figure).toBeVisible();
  const iframe = figure.locator("iframe");
  // Embed-mode flag + hash payload — both have to be present.
  await expect(iframe).toHaveAttribute(
    "data-src",
    /\/playground\/\?[^#]*embed=1[^#]*#src=/,
  );
});

test("an embed loads once, with the theme, when it nears the viewport", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  const docs: import("@playwright/test").Frame[] = [];
  page.on("request", (r) => {
    if (r.resourceType() === "document" && r.url().includes("/playground/?")) docs.push(r.frame());
  });
  await page.goto("./");
  const grep = page.locator("figure.fern-playground iframe[data-src*='&args=']");
  // Far below the first screen, so not loaded yet.
  await expect(grep).not.toHaveAttribute("src", /./);
  await grep.scrollIntoViewIfNeeded();
  await expect(grep).toHaveAttribute("src", /[?&]theme=dark/);
  const grepFrame = await (await grep.elementHandle())!.contentFrame();
  await page.waitForTimeout(1500);
  expect(docs.filter((f) => f === grepFrame).length).toBe(1);
});

test("the home page grep embed runs with its arguments and stdin", async ({
  page,
}) => {
  await page.goto("./");
  const iframe = page.locator("figure.fern-playground iframe[data-src*='&args=']");
  await expect(iframe).toHaveAttribute("data-src", /#src=[^&]+&args=[^&]+&stdin=/);
  await iframe.scrollIntoViewIfNeeded();
  const frame = page.frameLocator("figure.fern-playground iframe[data-src*='&args=']");
  await expect(frame.locator("#out")).toHaveText("fern frond\nfiddlehead fern\n", {
    timeout: 60_000,
  });
});

test("a fern code fence uses the shared token colours", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("./");
  // web/editor/fern-themes.json gives keywords #24603f in the light theme.
  const kw = page
    .locator(".expressive-code span", { hasText: /^function$/ })
    .first();
  await expect(kw).toHaveCSS("color", "rgb(36, 96, 63)");
});

test("the home page install card points at this site's install script", async ({
  page,
}) => {
  await page.goto("./");
  const card = page.locator(".fern-install");
  await expect(card.locator(".fern-cmd__text").first()).toHaveText(/^curl -fsSL \S+\/install\.sh \| sh$/);
  const res = await page.request.get("install.sh");
  expect(res.status()).toBe(200);
  expect(await res.text()).toMatch(/^#!\/bin\/sh\n/);
});

test("the home page shows the captured assembly for both targets", async ({ page }) => {
  await page.goto("./");
  const compiled = page.locator(".fern-compiled");
  await expect(compiled).toContainText("area.fern");
  await expect(compiled.getByRole("tab", { name: "arm64-linux" })).toBeVisible();
  await expect(compiled.getByRole("tab", { name: "x86-64-linux" })).toBeVisible();
  // The folded constant is marked.
  await expect(compiled.locator("mark").first()).toContainText("75");
  await expect(compiled).toContainText(/static executable: [\d,]+ bytes/);
});

test("the home page shows the bench ratios, the usage text and the editor features", async ({ page }) => {
  await page.goto("./");
  await expect(page.locator(".fern-bench-head__value").first()).toHaveText(/^\d+\.\d\d×$/);
  await expect(page.locator(".fern-captured").filter({ hasText: "fern -help" })).toContainText("usage: fern");
  await expect(page.locator(".fern-editor li")).not.toHaveCount(0);
  await expect(page.locator(".fern-editor")).toContainText("Go to definition");
});

test("minimal playground embed is wired read-only + autorun on the home page", async ({
  page,
}) => {
  await page.goto("./");
  // The landing "Hello, world" embed uses <FernPlayground minimal/>,
  // which renders <figure data-fern-minimal="1"> and a header reading
  // "▸ snippet" (not "▸ live snippet").
  const figure = page
    .locator("figure.fern-playground[data-fern-minimal='1']")
    .first();
  await expect(figure).toBeVisible();
  await expect(figure.locator("header")).toContainText("▸ snippet");
  const iframe = figure.locator("iframe");
  // Both the minimal flag and the forced autorun must reach the embed
  // URL — minimal snippets have no Run button, so autorun is mandatory.
  await expect(iframe).toHaveAttribute(
    "data-src",
    /\/playground\/\?[^#]*minimal=1[^#]*#src=/,
  );
  await expect(iframe).toHaveAttribute(
    "data-src",
    /\/playground\/\?[^#]*autorun=1[^#]*#src=/,
  );
});

test("embedded playground actually boots — the staged bundle is complete", async ({
  page,
}) => {
  await page.goto("./");
  // Enter the minimal "Hello, world" embed iframe and wait for the
  // playground to boot end-to-end. This guards the *staged* bundle:
  // index.html statically imports ./wasi-shim.js + ./wasi-http-shim.js,
  // so if the Pages/docs staging drops an asset the ES module aborts
  // and the status hangs forever on "loading runtime…". The other
  // embed tests only inspect the iframe's src attribute and would miss
  // that — this one loads the iframe.
  // An embed loads when it nears the viewport.
  await page.locator("figure.fern-playground[data-fern-minimal='1'] iframe").first().scrollIntoViewIfNeeded();
  const frame = page.frameLocator(
    "figure.fern-playground[data-fern-minimal='1'] iframe",
  );
  // Boot sentinel: status flips to a "ready" prefix once the wasm runtime is
  // up. Since #4590 the boot runs in its own script, decoupled from the
  // esm.sh CodeMirror import, so a CDN stall can no longer strand this at
  // "loading runtime…". The remaining variable is the ~12 MB playground.wasm
  // streaming-compile, which grows with every compiler feature and can spike
  // on a loaded shared runner — hence 90 s, not 30 s (a genuine boot failure
  // surfaces as "wasm load failed: …", so the longer window costs nothing on
  // the failure path).
  await expect(frame.locator("#status")).toContainText("ready", {
    timeout: 90_000,
  });
  // The minimal embed autoruns, so its output renders with no click.
  await expect(frame.locator("#out")).toContainText("hello, world", {
    timeout: 30_000,
  });
});

test("search modal opens via Ctrl/Cmd-K", async ({ page }) => {
  await page.goto("./");
  // Starlight ships pagefind-backed search; the trigger is
  // labelled "Search" and opens a dialog.
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByRole("dialog")).toBeVisible({ timeout: 5_000 });
});

// The tests below click each link, because a link can name a page that
// page.goto() reaches but the link itself does not. toBeVisible() alone
// would not find such a link.
test("home → hero Get started button navigates correctly", async ({ page }) => {
  await page.goto("./");
  await page.getByRole("link", { name: /Get started/i }).first().click();
  await expect(page).toHaveURL(/\/tutorial\/install\/?$/);
  await expect(page.locator("h1")).toContainText("Install");
});

test("home → hero Try in browser button targets the playground", async ({
  page,
}) => {
  await page.goto("./");
  const link = page.getByRole("link", { name: /Try in browser/i }).first();
  // The playground bundle is a separate Astro `public/` drop-in,
  // not a Starlight content page — asserting the href is enough
  // (clicking would race the wasm boot and isn't worth the flake).
  await expect(link).toHaveAttribute("href", /^\/playground\/?$/);
});

test("home → tutorial link navigates correctly", async ({ page }) => {
  await page.goto("./");
  await page.getByRole("link", { name: /^Tutorial$/ }).first().click();
  await expect(page).toHaveURL(/\/tutorial\/install\/?$/);
  await expect(page.locator("h1")).toContainText("Install");
});

test("home → why link navigates correctly", async ({ page }) => {
  await page.goto("./");
  await page.getByRole("link", { name: /^Why Fern$/ }).first().click();
  await expect(page).toHaveURL(/\/why\/?$/);
  await expect(page.locator("h1")).toContainText("Why Fern");
});

test("home → cookbook link navigates correctly", async ({ page }) => {
  await page.goto("./");
  await page.getByRole("link", { name: /^Cookbook$/ }).first().click();
  await expect(page).toHaveURL(/\/cookbook\/?$/);
  await expect(page.locator("h1")).toContainText("Cookbook");
  // Recipes are Fern code fences; the grammar registration means they
  // render as highlighted <code>, not as plain text.
  await expect(page.locator("main code").first()).toBeVisible();
});

test("releases page is reachable and links the nightly tag", async ({ page }) => {
  await page.goto("releases/");
  await expect(page.locator("h1")).toContainText("Releases");
  await expect(
    page.locator('main a[href*="releases/tag/nightly"]').first(),
  ).toBeVisible();
});

// The stdlib sidebar is built by stdlibSidebar() in astro.config.mjs
// rather than autogenerated, so the grouping is worth a guard: a module
// that loses its group would silently fall into "Other".
test("stdlib sidebar groups modules by purpose", async ({ page }) => {
  await page.goto("stdlib/string/");
  const sidebar = page.locator("nav, aside").first();
  await expect(sidebar.getByText("Networking", { exact: true })).toBeVisible();
  await expect(sidebar.getByText("WebAssembly", { exact: true })).toBeVisible();
  await expect(sidebar.getByText("Other", { exact: true })).toHaveCount(0);
});

test("home → reference link navigates correctly", async ({ page }) => {
  await page.goto("./");
  await page.getByRole("link", { name: /^Reference$/ }).first().click();
  await expect(page).toHaveURL(/\/reference\/syntax\/?$/);
});

test("home → standard library link navigates correctly", async ({ page }) => {
  await page.goto("./");
  await page.getByRole("link", { name: /Standard library/ }).first().click();
  await expect(page).toHaveURL(/\/stdlib\/?$/);
});

test("tutorial install → first-steps next-link navigates", async ({ page }) => {
  await page.goto("tutorial/install/");
  // The "Next: First steps →" link at the bottom of the install
  // page is the most-likely-to-regress case (relative-path
  // navigation inside a tutorial).
  await page
    .getByRole("link", { name: /Next: First steps/ })
    .first()
    .click();
  await expect(page).toHaveURL(/\/tutorial\/first-steps\/?$/);
});

test("coreutils page sorts, filters and opens a utility's workloads", async ({
  page,
}) => {
  await page.goto("coreutils/");
  await expect(page.locator("h1")).toContainText("Coreutils");
  await expect(page.locator(".fern-spec")).toContainText("Faster than GNU");

  const table = page.locator("[data-bench-table]");
  const names = table.locator("tbody tr:not([hidden]) th code");
  await expect(names.first()).toHaveText("[");

  await page.getByRole("button", { name: "GNU median" }).click();
  const first = Number(await table.locator("tbody tr").first().getAttribute("data-mg"));
  const second = Number(await table.locator("tbody tr").nth(1).getAttribute("data-mg"));
  expect(first).toBeGreaterThanOrEqual(second);

  await page.locator("[data-bench-filter]").fill("sha256");
  await expect(names).toHaveText(["sha256sum"]);

  await names.first().click();
  const details = page.locator("details#bench-sha256sum");
  await expect(details).toHaveAttribute("open", "");
  await expect(details.locator("tbody tr").first()).toBeVisible();
});

test("the sidebar numbers the tutorial steps without renaming the links", async ({ page }) => {
  await page.goto("tutorial/install/");
  const install = page.getByRole("link", { name: "Install", exact: true }).first();
  await expect(install).toBeVisible();
  const before = await install.evaluate((el) => getComputedStyle(el, "::before").content);
  expect(before).toContain("counter(fern-step");
});

test("the stdlib sidebar nests a module family under its parent", async ({ page }) => {
  await page.goto("stdlib/opus_silk_tables/");
  const current = page.locator('a[aria-current="page"]');
  await expect(current).toHaveText("opus_silk_tables");
  // The page sits in the opus_silk group, inside the opus group.
  const groups = await current.evaluate((el) => {
    const out = [];
    for (let d = el.closest("details"); d; d = d.parentElement?.closest("details") ?? null) {
      out.push(d.querySelector(":scope > summary")?.textContent?.trim());
    }
    return out;
  });
  expect(groups.slice(0, 2)).toEqual(["opus_silk", "opus"]);
});

test("the favicon link resolves", async ({ page }) => {
  await page.goto("./");
  const href = await page.locator('link[rel="shortcut icon"]').getAttribute("href");
  const res = await page.request.get(new URL(href!, page.url()).href);
  expect(res.status()).toBe(200);
  expect(await res.text()).toContain("<svg");
});

test("a docs page has its own social card", async ({ page }) => {
  await page.goto("tutorial/install/");
  const image = await page.locator('meta[property="og:image"]').getAttribute("content");
  expect(image).toMatch(/\/og\/tutorial\/install\.png$/);
  // The card is served from this build, whatever host the meta tag names.
  const res = await page.request.get(new URL(new URL(image!).pathname, page.url()).href);
  expect(res.status()).toBe(200);
  expect(res.headers()["content-type"]).toContain("image/png");
});

test("llms.txt indexes the docs, and llms-full.txt has their text", async ({ page }) => {
  const index = await page.request.get("llms.txt");
  expect(index.status()).toBe(200);
  const text = await index.text();
  expect(text).toMatch(/^# Fern\n\n> /);
  expect(text).toContain("## Tutorial");
  const full = await (await page.request.get("llms-full.txt")).text();
  expect(full).toContain("# Install");
  expect(full).not.toContain("<FernPlayground");
});

test("the comparison page has the same program in four languages", async ({ page }) => {
  await page.goto("compare/");
  for (const name of ["Fern", "Go", "Rust", "TypeScript"]) {
    await expect(page.getByRole("tab", { name, exact: true }).first()).toBeVisible();
  }
  await expect(page.locator("table")).toContainText("Option[T]");
});

test("a cookbook recipe runs with its stdin", async ({ page }) => {
  await page.goto("cookbook/");
  const iframe = page.locator("figure.fern-playground iframe[data-src*='&stdin=']").first();
  await iframe.scrollIntoViewIfNeeded();
  const frame = page.frameLocator("figure.fern-playground iframe[data-src*='&stdin=']").first();
  await expect(frame.locator("#out")).toHaveText("fern\nfrond\nspore\n", { timeout: 60_000 });
});

test("the CLI tutorial grep runs with its arguments and stdin", async ({ page }) => {
  await page.goto("tutorial/cli-tool/");
  const sel = "figure.fern-playground iframe[data-src*='&args=']";
  await page.locator(sel).first().scrollIntoViewIfNeeded();
  await expect(page.frameLocator(sel).first().locator("#out")).toHaveText("2:two fern\n", { timeout: 60_000 });
});

test("an MDX page renders its Markdown tables", async ({ page }) => {
  await page.goto("tutorial/cli-tool/");
  await expect(page.locator(".sl-markdown-content table").first()).toContainText("process.arguments()");
});

test("the home page shows captured diagnostics with the suggested fix", async ({ page }) => {
  await page.goto("./");
  const diag = page.locator(".fern-captured:has(starlight-tabs)").filter({ hasText: "missing-arm.fern" });
  await expect(diag).toContainText("error[E030]");
  await diag.getByRole("tab", { name: "A typo" }).click();
  await expect(diag).toContainText("help: replace `totl` with `total`");
});

test("the function search finds a declaration and links to its entry", async ({ page }) => {
  await page.goto("stdlib/functions/");
  await expect(page.locator("#fn-status")).toContainText("declarations in the index");
  await page.locator("#fn-query").fill("levenshtein");
  const first = page.locator("#fn-results a").first();
  await expect(first).toHaveText("levenshtein");
  const href = (await first.getAttribute("href"))!;
  expect(href).toMatch(/\/stdlib\/strdist\/#levenshtein$/);
  await first.click();
  await expect(page.locator("#levenshtein")).toBeVisible();
});

test("a stdlib page links each declaration and its edit link to the source", async ({ page }) => {
  await page.goto("stdlib/json/");
  const source = page.locator('a:text("Source")').first();
  await expect(source).toHaveAttribute("href", /\/blob\/main\/internal\/stdlib\/std\/json\.fern\.md\?plain=1#L\d+$/);
  await expect(page.getByRole("link", { name: /Edit page/ })).toHaveAttribute(
    "href",
    "https://github.com/JakeChampion/lang/edit/main/internal/stdlib/std/json.fern.md",
  );
});

test("the benchmarks page lists every run with its machine", async ({ page }) => {
  await page.goto("benchmarks/");
  const tables = page.locator("table.fern-trend-table");
  await expect(tables).toHaveCount(2);
  // The run by hand on 2026-10-12 is in the table, but not on a trend line.
  await expect(tables.first()).toContainText("2026-10-12");
  await expect(tables.first()).toContainText("another machine");
  await expect(tables.first()).toContainText("GitHub-hosted runner");
});

test("a fern code block that is a whole program links to the playground", async ({ page }) => {
  await page.goto("cookbook/");
  // "Read a file" is static code, because it needs a file. Its link holds
  // the program.
  const hrefs = await page.locator(".fern-run-link a").evaluateAll((as) => as.map((a) => a.getAttribute("href")!));
  const programs = hrefs.map((h) => Buffer.from(h.split("#src=")[1], "base64url").toString());
  expect(hrefs.every((h) => /^\/playground\/#src=[A-Za-z0-9_-]+$/.test(h))).toBe(true);
  expect(programs.some((p) => p.includes('filesystem.read("notes.txt")'))).toBe(true);
  await expect(page.locator(".fern-run-link a").first()).toHaveText("Open in playground →");
});

test("a fern fragment has no playground link", async ({ page }) => {
  await page.goto("reference/language-features/");
  // The f-string block is a fragment, with no main.
  const block = page.locator(".expressive-code", { hasText: 'f"hello, {name}' }).first();
  await expect(block).toBeVisible();
  await expect(block.locator(".fern-run-link")).toHaveCount(0);
});

test("a tutorial exercise has its goal", async ({ page }) => {
  await page.goto("tutorial/first-steps/");
  const iframe = page.locator("figure.fern-playground iframe[data-src*='&expect=']");
  await iframe.scrollIntoViewIfNeeded();
  const frame = page.frameLocator("figure.fern-playground iframe[data-src*='&expect=']");
  await expect(frame.locator("#exerciseGoal")).toHaveText("1\n2\n3\n4\n5\n", { timeout: 60_000 });
});

test("the embeds of one page share one download of playground.wasm", async ({ page }) => {
  await page.setViewportSize({ width: 1350, height: 940 });
  let requests = 0;
  page.on("request", (r) => { if (r.url().endsWith("/playground.wasm")) requests++; });
  await page.goto("tutorial/types/");
  // Two embeds are near the first screen at this size.
  const frames = page.locator("figure.fern-playground iframe[src]");
  await expect(frames).toHaveCount(2, { timeout: 60_000 });
  for (const i of [0, 1]) {
    await expect(frames.nth(i).contentFrame().locator("#status")).toContainText("ready", { timeout: 90_000 });
  }
  expect(requests).toBe(1);
});

test("a captured diagnostic links to the page for its code", async ({ page }) => {
  await page.goto("./");
  const link = page.getByRole("link", { name: "What E030 means, and the fix" });
  await expect(link).toHaveAttribute("href", "/errors/e030/");
  await link.click();
  await expect(page.locator("h1")).toContainText("E030: match is not exhaustive");
  await expect(page.locator(".expressive-code").first()).toContainText("enum Status");
});

test("the error code index lists each kind of code", async ({ page }) => {
  await page.goto("errors/");
  await expect(page.getByRole("heading", { name: "Errors", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "E030", exact: true })).toHaveAttribute("href", "e030/");
});


test("the playground compiles its runtime outside the page thread", async ({ page }) => {
  await page.addInitScript(() => {
    WebAssembly.compileStreaming = () => Promise.reject(new Error("compile on the page thread"));
  });
  await page.goto("tutorial/types/");
  const frame = page.frameLocator("figure.fern-playground iframe").first();
  await expect(frame.locator("#status")).toContainText("ready", { timeout: 90_000 });
  await expect(frame.locator("#out")).toContainText("0,0", { timeout: 90_000 });
});

test("a runtime compile error reaches the playground status", async ({ page }) => {
  await page.route("**/playground.wasm", (route) => route.fulfill({ status: 500, body: "test refusal" }));
  await page.goto("tutorial/types/");
  const frame = page.frameLocator("figure.fern-playground iframe").first();
  await expect(frame.locator("#status")).toContainText("wasm load failed:", { timeout: 60_000 });
});
