// The reader's wheel helpers must finish one input before measuring where
// to send the next. WebKit animates a wheel across several frames, and
// waiting for any movement lets queued inputs carry a row out of sight.
const assert = require("node:assert/strict");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { wheelTo, reach } = require("./reader.cjs");

for (const engine of ["chromium", "webkit"]) {
  test(`${engine}: a wheel reaches the current end when the page becomes shorter`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const page = await browser.newPage({ viewport: { width: 420, height: 480 } });
    await page.setContent(`
      <style>
        body { margin: 0 }
        .view { height: 400px; overflow: auto }
        #space { height: 100px }
        #target { height: 40px }
        #tail { height: 900px }
      </style>
      <main class="view" id="view-test">
        <div id="space"></div><button id="target">setting</button><div id="tail"></div>
      </main>
    `);
    await page.evaluate(() => {
      const view = document.querySelector(".view");
      view.scrollTop = view.scrollHeight;
      // A row being replaced can shorten the view after the reader has
      // measured it, as opening another agent's settings does.
      view.addEventListener("wheel", () => {
        document.querySelector("#tail").style.height = "600px";
      }, { once: true, passive: false });
    });
    const target = page.locator("#target");
    await reach(page, target);
    assert(await target.evaluate((e) => { const b = e.getBoundingClientRect(); return b.top >= 0 && b.bottom <= 400; }), "the control is wholly in view");
  });

  for (const where of ["middle", "bottom", "above"]) {
    test(`${engine}: the reader finishes each wheel toward ${where}`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      t.after(() => browser.close());
      const page = await browser.newPage({ viewport: { width: 420, height: 480 } });
      await page.setContent(`
        <style>
          body { margin: 0 }
          .view { position: absolute; top: 46px; bottom: 0; width: 100%; overflow: auto }
          #space { height: ${where === "above" ? 0 : 1080}px }
          #target { height: 70px }
          #tail { height: ${where === "bottom" ? 0 : 1500}px }
        </style>
        <main class="view" id="view-test">
          <div id="space"></div><div id="target">a setting row</div><div id="tail"></div>
        </main>
      `);
      await page.evaluate((above) => {
        window.wheels = [];
        let wanted;
        const view = document.querySelector(".view");
        if (above) view.scrollTop = 900;
        view.addEventListener("wheel", (event) => {
          wheels.push({ at: view.scrollTop, previous: wanted, delta: event.deltaY });
          wanted = Math.max(0, Math.min(view.scrollHeight - view.clientHeight, view.scrollTop + event.deltaY));
        // Measure before this wheel's default scroll. Chromium can deliver a
        // passive listener after the compositor has already moved the view.
        }, { passive: false });
      }, where === "above");

      const target = page.locator("#target");
      if (where === "above") await reach(page, target);
      else await wheelTo(page, target, 200);
      const result = await page.evaluate(() => {
        const view = document.querySelector(".view"), target = document.querySelector("#target");
        const v = view.getBoundingClientRect(), r = target.getBoundingClientRect();
        return { wheels, top: r.top, bottom: r.bottom, viewTop: v.top, viewBottom: v.bottom };
      });
      const early = result.wheels.filter((wheel) => wheel.previous !== undefined && Math.abs(wheel.at - wheel.previous) >= 1);
      assert.equal(early.length, 0, `the next wheel starts before the last landed: ${JSON.stringify(early.slice(0, 6))}`);
      assert(result.wheels.length > 1, "the reader made several real wheel inputs");
      assert(result.top >= result.viewTop && result.bottom <= result.viewBottom, JSON.stringify(result));
    });
  }
}
