from pathlib import Path
selectors = {
    "partner-tile-top": "#addSheet .tile.two .n",
    "usage-row-logo-top": "#usageAgents .row.stat .who .name",
    "routing-group-row-align": ".rt-group .nm b",
}
for name, selector in selectors.items():
    path = Path("internal/gui/tests") / (name + ".test.cjs")
    source = path.read_text()
    anchor = "        const seen = [];"
    assert source.count(anchor) == 1
    observe = """        await page.evaluate(() => document.fonts.ready);
        await require("./reader.cjs").settled(page);
        if (engine === "chromium") {
          const cdp = await page.context().newCDPSession(page);
          await cdp.send("DOM.enable"); await cdp.send("CSS.enable");
          const {root} = await cdp.send("DOM.getDocument");
          const {nodeIds} = await cdp.send("DOM.querySelectorAll", {nodeId:root.nodeId, selector:SELECTOR});
          const fonts = [];
          for (const nodeId of nodeIds) fonts.push(await cdp.send("CSS.getPlatformFontsForNode", {nodeId}));
          console.log("[DEBUG-used-fonts]", engine, lang, width, JSON.stringify(fonts));
          await cdp.detach();
        }
        console.log("[DEBUG-icon-font]", engine, lang, width, JSON.stringify(await page.evaluate((selector) => {
          const e = document.querySelector(selector), s = getComputedStyle(e);
          const ctx = document.createElement("canvas").getContext("2d");
          ctx.font = s.font;
          const measure = text => { const m=ctx.measureText(text); return {width:m.width, ascent:m.actualBoundingBoxAscent, descent:m.actualBoundingBoxDescent, fontAscent:m.fontBoundingBoxAscent, fontDescent:m.fontBoundingBoxDescent}; };
          return {font:s.font, family:s.fontFamily, lineHeight:s.lineHeight, text:e.textContent, fontStatus:document.fonts.status, cap:measure("H"), cjk:measure("审码"), textBox:CSS.supports("text-box", "trim-start cap alphabetic"), userAgent:navigator.userAgent};
        }, SELECTOR)));
""".replace("SELECTOR", repr(selector))
    path.write_text(source.replace(anchor, observe + anchor))

path = Path("internal/gui/tests/usage-ledger-chart.test.cjs")
source = path.read_text()
needle = '      assert(Math.abs(g.th.y - g.r.y - ((g.r.height - g.th.height) * b.top) / (b.height - b.client)) <= 1.5, "the thumb follows the scroll");'
assert source.count(needle) == 1
observe = """      console.log("[DEBUG-ledger-scroll]", engine, JSON.stringify({beforeBox:b, measuredRail:g, now:await p.evaluate(() => {
        const rank = document.getElementById("ledRank"), rail = document.getElementById("ledRail"), thumb = rail.firstChild;
        const r=rail.getBoundingClientRect(), t=thumb.getBoundingClientRect();
        return {top:rank.scrollTop,height:rank.scrollHeight,client:rank.clientHeight,railY:r.y,railHeight:r.height,thumbY:t.y,thumbHeight:t.height};
      })}));
"""
path.write_text(source.replace(needle, observe + needle))
