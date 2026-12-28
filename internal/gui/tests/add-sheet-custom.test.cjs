// Run with Node's test runner and Playwright on the module path; see README.md.
// The add sheet's custom provider is in sight as the sheet opens (jackutan on
// X: hard to find): a button beside the search, above every preset, kept
// while searching, where it was one line under every section and gone while
// searching. A search that finds nothing still offers "Add it as a custom
// provider". Every language, wide and narrow; the API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { openAdd } = require("./reader.cjs");

const assets = path.resolve(process.env.MAGPIE_ASSETS || path.join(__dirname, "../assets"));

const preset = (id, name, kind) => ({ id, name, icon: "openai", kind, chat: `https://api.${id}.example.com/v1`, added: false });
// enough presets that the sections run past a short window
const presets = [];
for (const kind of ["vendor", "relay", "local"]) for (let i = 0; i < 18; i++) presets.push(preset(kind + i, kind[0].toUpperCase() + kind.slice(1) + " " + i, kind));
const providers = [{ id: "openrouter", name: "OpenRouter", icon: "openai", preset: "relay0", models: [], agents: [], key: { set: true, masked: "sk-…ab12" } }];

function server(lang, list = providers) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/providers") return json({ providers: list, presets, excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const L = {
  en: { custom: "Custom provider", hint: "any OpenAI or Anthropic compatible URL", none: "Add it as a custom provider" },
  zh: { custom: "自定义供应商", hint: "任意 OpenAI / Anthropic 兼容的 URL", none: "添加为自定义供应商" },
  "zh-TW": { custom: "自定義供應商", hint: "任意 OpenAI / Anthropic 相容的 URL", none: "新增為自定義供應商" },
  ja: { custom: "カスタムプロバイダ", hint: "OpenAI または Anthropic 互換の任意の URL", none: "カスタムプロバイダとして追加" },
  de: { custom: "Benutzerdefinierter Anbieter", hint: "jede OpenAI- oder Anthropic-kompatible URL", none: "Als benutzerdefinierten Anbieter hinzufügen" },
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const next of [false, true]) {
    test(`${engine}: late custom-provider fields leave a ${next ? "replaced" : "closing"} editor alone`, { timeout: 30000 }, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      const release = Promise.withResolvers();
      t.after(async () => { release.resolve(); await browser.close(); });
      const page = await browser.newPage({ viewport: { width: 1100, height: 760 }, reducedMotion: "reduce" });
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      const relays = ["first", "next"].map((id, i) => ({
        id, name: id + " Relay", icon: "generic", chat: `https://${id}.example.com/v1`, responses: "", anthropic: "", catalog: "",
        models: [{ id: id + "-model", name: id + "-model", on: true }], chosen: [id + "-model"],
        contexts: { [id + "-model"]: (i + 1) * 64000 }, topUpRate: (i + 1) / 10, maxImages: { "*": i + 4 },
        modelsURL: `https://${id}.example.com/models`, mediaURL: `https://${id}.example.com/images`,
        agents: [], fallback: [], headers: {}, keyList: [], key: { set: true, masked: "sk-…one" }, proxy: "",
      }));
      // modelorder is a prerequisite of advgroups, so holding it would
      // prevent the editor itself from opening instead of delaying a row.
      const modules = ["/keyrates.js", "/moreurls.js", "/maximages.js", "/modellimits.js"];
      const requested = new Map(modules.map((name) => [name, Promise.withResolvers()]));
      const serve = server("en", relays);
      await page.route("**/*", async (route) => {
        const pending = requested.get(new URL(route.request().url()).pathname);
        if (pending) { pending.resolve(); await release.promise; }
        await serve(route);
      });
      // Hold the exit from its first frame: a closing editor is still
      // connected even though cancelEdit has already cleared its draft.
      await page.addInitScript(() => {
        const animate = Element.prototype.animate;
        Element.prototype.animate = function () {
          const a = animate.apply(this, arguments);
          if (window.holdClose && this.matches("#modal, #modal > .dialog") && this.closest("#modal").classList.contains("out")) a.pause();
          return a;
        };
      });
      await page.goto("http://magpie.test/?view=providers");
      const editor = page.locator("#modal:not([hidden]) .editor");
      await page.locator('.row.provider[data-id="first"] .pv-handle').click();
      await editor.getByRole("button", { name: "Model settings", exact: true }).click();
      await Promise.all([...requested.values()].map((pending) => pending.promise));
      await page.evaluate(() => {
        window.lateEditor = document.querySelector("#modal .editor");
        window.lateDraft = draft;
        window.holdClose = true;
      });
      // Model settings is its own sheet: the first Escape closes only
      // that sheet, and the second starts the provider editor's exit.
      await page.keyboard.press("Escape");
      await page.locator(".msheet").waitFor({ state: "detached" });
      await page.keyboard.press("Escape");
      await page.waitForFunction(() => draft === null && document.querySelector("#modal").classList.contains("out"));
      assert.equal(await page.evaluate(() => window.lateEditor.isConnected), true, "the old fields still have their places during the exit");
      if (next) {
        await page.locator('.row.provider[data-id="next"] .pv-handle').click();
        await editor.getByRole("button", { name: "Model settings", exact: true }).click();
        assert.equal(await page.evaluate(() => draft !== window.lateDraft && draft.id === "next"), true, "another provider owns the current draft");
      }
      release.resolve();
      // Await the same module promises, then a frame, so every original
      // import callback has had its turn before checking the old editor.
      await page.evaluate(async (modules) => {
        await Promise.all(modules.map((name) => import(name)));
        await new Promise((resolve) => requestAnimationFrame(resolve));
      }, modules);
      assert.deepEqual(errors, [], "late fields must not read a cleared draft");
      assert.equal(await page.evaluate(() => window.lateEditor.querySelectorAll(".top-up-rate, .media-url, .max-images, .mlimit").length), 0, "no late fields are drawn in the old editor");
      if (!next) {
        await page.evaluate(() => {
          window.holdClose = false;
          const modal = document.querySelector("#modal");
          for (const a of [...modal.getAnimations(), ...modal.firstElementChild.getAnimations()]) a.finish();
        });
        await page.locator("#modal").waitFor({ state: "hidden" });
        await page.locator('.row.provider[data-id="next"] .pv-handle').click();
        await editor.getByRole("button", { name: "Model settings", exact: true }).click();
      }
      // The cached modules still draw the current provider's saved values.
      await editor.locator(".top-up-rate").waitFor({ state: "attached" });
      await editor.locator('.mlimit[data-limit="contexts"] input').waitFor({ state: "attached" });
      assert.equal(await editor.locator(".top-up-rate").inputValue(), "0.2");
      assert.equal(await editor.getByPlaceholder("https://…/v1/models", { exact: true }).inputValue(), relays[1].modelsURL);
      assert.equal(await editor.locator(".media-url").inputValue(), relays[1].mediaURL);
      assert.equal(await editor.locator(".max-images").inputValue(), "5");
      assert.equal(await editor.locator('.mlimit[data-limit="contexts"] input').inputValue(), "128K");
      assert.deepEqual(errors, []);
    });
  }

  test(engine + ": the custom provider is in sight as the add sheet opens", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of Object.keys(L)) for (const width of [980, 761, 420]) {
      await t.test(lang + " " + width, async () => {
        const w = L[lang];
        const ctx = await browser.newContext({ viewport: { width, height: 560 }, reducedMotion: "reduce" });
        t.after(() => ctx.close());
        const page = await ctx.newPage();
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang));
        await page.goto("http://magpie.test/?view=providers");
        await openAdd(page);
        const sheet = page.locator("#addSheet");
        await sheet.locator(".tile").first().waitFor();

        // beside the search, above the first preset, in the window as it opens
        const custom = sheet.locator(".row-head .custom");
        assert.equal(await custom.count(), 1);
        assert.equal((await custom.textContent()).trim(), w.custom);
        assert.equal(await custom.getAttribute("title"), w.hint);
        const box = await page.evaluate(() => {
          const r = (e) => e.getBoundingClientRect();
          const c = document.querySelector("#addSheet .row-head .custom"), head = c.parentElement, find = head.querySelector(".find");
          const tile = document.querySelector("#addSheet .tile");
          const els = [...head.children].map(r);
          return {
            c: r(c), find: r(find), tile: r(tile), head: r(head), sheet: r(document.querySelector("#addSheet")), vw: innerWidth, vh: innerHeight,
            overlap: els.some((a, i) => els.some((b, j) => i < j && a.width && b.width && a.left < b.right - 0.5 && b.left < a.right - 0.5 && a.top < b.bottom - 0.5 && b.top < a.bottom - 0.5)),
            out: [...head.children].filter((e) => r(e).width && (r(e).left < r(head).left - 1 || r(e).right > Math.min(r(head).right, innerWidth) + 1)).map((e) => e.textContent || e.className),
            wraps: c.scrollWidth > c.clientWidth + 1, lines: Math.round(r(c).height),
          };
        });
        assert(box.c.top >= 0 && box.c.bottom <= box.vh, "in the window: " + JSON.stringify(box.c));
        assert(box.c.left >= box.sheet.left - 1 && box.c.right <= Math.min(box.sheet.right, box.vw) + 1, "inside the sheet: " + JSON.stringify([box.c, box.sheet]));
        assert(box.c.bottom <= box.tile.top, "above the presets");
        assert(Math.abs((box.c.top + box.c.bottom) / 2 - (box.find.top + box.find.bottom) / 2) <= 2, "on the search's line");
        assert(!box.overlap, "the head's controls apart");
        assert(box.out.length === 0, "the head's controls inside the sheet: " + box.out);
        assert(!box.wraps && box.lines <= 26, "one line, unclipped: " + box.lines);
        if (process.env.ARTIFACT_DIR) await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `${engine}-${lang}-${width}.png`) });
        // no second entry at the foot
        assert.equal(await sheet.locator(".custom-foot").count(), 0);

        // kept while a search finds something
        await sheet.locator(".find").fill(lang === "en" ? "relay 1" : "Relay 1");
        await sheet.locator(".tile").first().waitFor();
        assert(await custom.isVisible());
        // and one that finds nothing still offers it in its line
        await sheet.locator(".find").fill("zzqq");
        const none = sheet.locator(".none button", { hasText: w.none });
        await none.waitFor();
        assert(await custom.isVisible());
        await none.click();
        await page.locator(".editor.new").waitFor();
        await page.keyboard.press("Escape");
        await page.locator("#modal").waitFor({ state: "hidden" });

        // the head's button opens the custom editor
        await sheet.locator(".find").fill("");
        await custom.click();
        await page.locator(".editor.new").waitFor();
        assert.deepEqual(errors, []);
      });
    }
  });
}
