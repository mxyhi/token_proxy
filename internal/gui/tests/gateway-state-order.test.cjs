// The port holder comes from state, while the card's running status comes
// from providers. Hold either reply until the other has been consumed: a
// visible card alone does not mean both reads finished.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = process.env.MAGPIE_ASSETS || path.resolve(__dirname, "../assets");
function held() {
  let release;
  const promise = new Promise((r) => { release = r; });
  return { promise, release };
}

async function openPage(t, engine, populated = false) {
  const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch());
  const page = await browser.newPage({ viewport: { width: 420, height: 520 }, reducedMotion: "reduce" });
  page.setDefaultTimeout(5000);
  page.setDefaultNavigationTimeout(60000);
  const gates = { state: held(), providers: held() }, errors = [];
  let holder = { port: "8848", name: "nginx", pid: 77 }, failState = false;
  t.after(async () => {
    gates.state.release();
    gates.providers.release();
    await browser.close();
  });
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", async (route) => {
    const url = new URL(route.request().url()), json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: 'window.bootPrefs={lang:"en",theme:"light",web:true};' });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") {
      await gates.state.promise;
      if (failState) return route.fulfill({ status: 500, body: "state unavailable" });
      return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" }, gatewayHeld: holder });
    }
    if (url.pathname === "/api/providers") {
      await gates.providers.promise;
      return json({ providers: populated ? [{ id: "fixture", name: "Fixture", icon: "generic", models: [], agents: [] }] : [],
        gateway: { running: false, mine: false, window: true, url: "http://127.0.0.1:8848", calls: [], groups: [], models: 0 } });
    }
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file), contentType });
  });
  await page.goto("http://magpie.test/?view=gateway");
  return { page, gates, errors, holder: (v) => { holder = v; }, failState: (v) => { failState = v; } };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const first of ["providers", "state"]) for (const populated of [false, true]) {
    test(`${engine}: gateway names its port holder when ${first} arrives first (${populated ? "configured" : "empty"} Providers)`, async (t) => {
      const { page, gates, errors } = await openPage(t, engine, populated);
      gates[first].release();
      await page.waitForFunction((read) => read === "providers" ? !!providers : !!load.done, first);
      const before = await page.locator("#gateway").textContent();
      const cardBefore = await page.locator("#gateway .state").count();
      gates[first === "providers" ? "state" : "providers"].release();
      // Both replies have been applied and load() has finished, so an old
      // line here is a missed repaint rather than an assertion racing I/O.
      await page.waitForFunction(() => !!providers && typeof load.at === "number");
      const after = await page.locator("#gateway .sub").textContent();
      t.diagnostic(JSON.stringify({ first, populated, before, after, stateApplied: await page.evaluate(() => !!state.gatewayHeld) }));
      assert.match(after, /Port 8848 is in use by nginx \(pid 77\): quit it/);
      assert.equal(cardBefore, 0, "keep the skeleton until both initial reads are known");
      assert.deepEqual(errors, []);
    });
  }

  test(`${engine}: a state-only change updates an already opened gateway even behind Providers`, async (t) => {
    const f = await openPage(t, engine), { page, gates } = f;
    gates.state.release();
    await page.waitForFunction(() => !!load.done);
    gates.providers.release();
    await page.waitForFunction(() => typeof load.at === "number");
    await page.locator("#gateway .state").evaluate((el) => { el.dataset.sameCard = "kept"; });
    await page.evaluate(() => load(true));
    assert.equal(await page.locator("#gateway .state").getAttribute("data-same-card"), "kept", "unchanged state keeps the card and its focus");
    await page.evaluate(() => show("providers"));
    assert.equal(await page.evaluate(() => adding), true, "an empty Providers page has its Add sheet open");
    f.holder({ port: "8848", tailscale: true, alt: "8443" });
    await page.evaluate(() => load(true));
    assert.match(await page.locator("#gateway .sub").textContent(), /Tailscale's serve or funnel has port 8848/);
    await page.evaluate(() => show("gateway"));
    await page.locator("#gateway .state").waitFor();
    assert.match(await page.locator("#gateway .sub").textContent(), /tailscale serve --https=8443/);
    f.holder(undefined);
    await page.evaluate(() => load(true));
    assert.match(await page.locator("#gateway .sub").textContent(), /start it with magpie serve/);
    assert.deepEqual(f.errors, []);
  });

  test(`${engine}: a failed first state read stays unknown and can be retried`, async (t) => {
    const f = await openPage(t, engine), { page, gates } = f;
    f.failState(true);
    gates.providers.release();
    await page.waitForFunction(() => !!providers);
    gates.state.release();
    await page.waitForFunction(() => typeof load.at === "number");
    assert.equal(await page.locator("#gateway .state").count(), 0, "a failed state read is not an unoccupied port");
    assert.equal(await page.locator("#view-gateway").getAttribute("aria-busy"), "true");
    f.failState(false);
    await page.evaluate(() => load(true));
    assert.match(await page.locator("#gateway .sub").textContent(), /Port 8848 is in use by nginx \(pid 77\): quit it/);
    assert.deepEqual(f.errors, []);
  });
}
