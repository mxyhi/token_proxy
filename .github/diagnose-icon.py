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
    observe = """        console.log("[DEBUG-icon-font]", engine, lang, width, JSON.stringify(await page.evaluate((selector) => {
          const e = document.querySelector(selector), s = getComputedStyle(e);
          const ctx = document.createElement("canvas").getContext("2d");
          ctx.font = s.font;
          const measure = text => { const m=ctx.measureText(text); return {width:m.width, ascent:m.actualBoundingBoxAscent, descent:m.actualBoundingBoxDescent, fontAscent:m.fontBoundingBoxAscent, fontDescent:m.fontBoundingBoxDescent}; };
          return {font:s.font, family:s.fontFamily, lineHeight:s.lineHeight, text:e.textContent, fontStatus:document.fonts.status, cap:measure("H"), cjk:measure("审码"), textBox:CSS.supports("text-box", "trim-start cap alphabetic"), userAgent:navigator.userAgent};
        }, SELECTOR)));
""".replace("SELECTOR", repr(selector))
    path.write_text(source.replace(anchor, observe + anchor))
