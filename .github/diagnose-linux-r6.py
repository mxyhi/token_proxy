"""Only add observations to fixed c724 test fixtures; product assets stay intact."""
from pathlib import Path
import hashlib
import json

root = Path("internal/gui/tests")

def edit(name, replacements):
    p = root / (name + ".test.cjs")
    s = p.read_text()
    before = hashlib.sha256(s.encode()).hexdigest()
    for old, new in replacements:
        assert s.count(old) == 1, (name, old, s.count(old))
        s = s.replace(old, new)
    p.write_text(s)
    print(json.dumps({"instrumented": str(p), "before": before, "after": hashlib.sha256(s.encode()).hexdigest()}))

listen = """
        page.on("console", (m) => { if (m.text().startsWith("PROBE ")) console.log(m.text()); });
"""
edit("group-disabled-contrast", [
    ("  const rgba = (c) =>", """  console.log("PROBE contrast " + JSON.stringify({connected:e.isConnected,tag:e.tagName,cls:e.className,color:getComputedStyle(e).color,chain:Array.from((function*(){for(let n=e;n;n=n.parentElement)yield n;})()).map(n=>({tag:n.tagName,cls:n.className,bg:getComputedStyle(n).backgroundColor,opacity:getComputedStyle(n).opacity}))}));
  const rgba = (c) =>"""),
    ('        t.after(() => browser.close());', '        t.after(() => browser.close());' + listen),
])

edit("update-auto", [
    ('        assert.ok(await view.evaluate((v) => v.scrollHeight > v.clientHeight + 10), "Settings must be able to scroll at 420");', """
        assert.ok(await view.evaluate((v) => v.scrollHeight > v.clientHeight + 10), "Settings must be able to scroll at 420");
        await page.evaluate(() => {
          window.__heightProbe = [];
          addEventListener("click", (e) => {
            if (!e.target.closest("#about")) return;
            const chain = [];
            for (let n=e.target;n && !n.classList.contains("view");n=n.parentElement) chain.push({tag:n.tagName,cls:n.className,height:n.getBoundingClientRect().height,top:n.getBoundingClientRect().top});
            window.__heightProbe.push({when:"click",chain,heldHeight:held?.height,heldTop:held?.top,scroll:document.querySelector("#view-settings").scrollTop});
            requestAnimationFrame(()=>window.__heightProbe.push({when:"frame",heldHeight:held?.height,scroll:document.querySelector("#view-settings").scrollTop,chain:held?.chain.slice(0,5).map(([n,y])=>({connected:n.isConnected,tag:n.tagName,cls:n.className,height:n.getBoundingClientRect().height,y,now:onScreen(n,held.v)}))}));
          }, true);
        });"""),
    ('        assert.equal(await view.evaluate((v) => v.scrollTop), 0, "a view at its top stays at its top");', """
        console.log("PROBE update-auto " + JSON.stringify({engine,lang,records:await page.evaluate(()=>window.__heightProbe)}));
        assert.equal(await view.evaluate((v) => v.scrollTop), 0, "a view at its top stays at its top");"""),
])

geometry = """async function observe(p, loc, label) {
  const state = await loc.evaluateAll((es) => es.map(e => {
    const v=e.closest(".view"),b=e.getBoundingClientRect(),r=v?.getBoundingClientRect();
    return {connected:e.isConnected,tag:e.tagName,cls:e.className,top:b.top,bottom:b.bottom,viewTop:r?.top,viewBottom:r?.bottom,scroll:v?.scrollTop,active:document.activeElement?.className};
  }));
  console.log("PROBE usage " + JSON.stringify({label,state}));
}
"""
edit("usage-agents-other", [
    ("async function bring(p, loc) {", geometry + "async function bring(p, loc) {"),
    ('{ await p.waitForTimeout(150); return; }', '{ await observe(p,loc,"bring-before-pause"); await p.waitForTimeout(150); await observe(p,loc,"bring-return"); return; }'),
    ('          await moreBtn.click();', '          await observe(p,moreBtn,"before-more-click"); await moreBtn.click();'),
    ('          await other.focus();', '          await observe(p,other,"before-focus"); await other.focus(); await observe(p,other,"after-focus");'),
])
edit("click-scroll", [
    ('        assert((await scrollTop()) > was + 100, `the late-heard wheel must scroll the view${click ? " after a click" : ""}`);', """
        console.log("PROBE click-wheel " + JSON.stringify({engine,click,was,now:await scrollTop(),state:await page.evaluate(()=>({heard:window.__wheelsHeard,purposeUntil,now:performance.now(),readerAt:readerAt.get(document.querySelector("#view-routing")),scroll:document.querySelector("#view-routing").scrollTop}))}));
        assert((await scrollTop()) > was + 100, `the late-heard wheel must scroll the view${click ? " after a click" : ""}`);"""),
])
edit("account-refresh-holds", [
    ('        const rowAt = await row.evaluate((r) => r.getBoundingClientRect().top);', """        const before = await page.evaluate(() => {const b=document.querySelector(".editor .ebody"),r=document.querySelector('.editor .acc[data-account-id="u1@example.com"]');return {row:r.getBoundingClientRect().top,scroll:b.scrollTop,body:b.getBoundingClientRect().top,height:r.getBoundingClientRect().height};});
        const rowAt = await row.evaluate((r) => r.getBoundingClientRect().top);"""),
    ('        assert.ok(Math.abs(rowNow - (rowAt - moved)) <= 1,', """        console.log("PROBE account-wheel " + JSON.stringify({engine,at,dy,before,rowAt,was,moved,rowNow,after:await page.evaluate(()=>{const b=document.querySelector(".editor .ebody"),r=document.querySelector('.editor .acc[data-account-id="u1@example.com"]');return {row:r.getBoundingClientRect().top,scroll:b.scrollTop,body:b.getBoundingClientRect().top,height:r.getBoundingClientRect().height};})}));
        assert.ok(Math.abs(rowNow - (rowAt - moved)) <= 1,"""),
])

# The media capability runs in every frame; no permissions or codecs are changed.
edit("artifact-dictation", [
    ('  page.on("pageerror", (e) => errors.push(String(e)));', '  page.on("pageerror", (e) => errors.push(String(e)));' + listen),
    ('  out.served = !!d;', """  out.capabilities = {recorder:typeof MediaRecorder,stream:typeof MediaStream,audio:typeof AudioContext,secure:isSecureContext,mediaDevices:typeof navigator.mediaDevices};
  console.log("PROBE dictation " + JSON.stringify(out.capabilities));
  out.served = !!d;"""),
    ('  window.__mic = { calls: 0, deny: false, gain: null };', """  console.log("PROBE dictation-shell " + JSON.stringify({recorder:typeof MediaRecorder,stream:typeof MediaStream,audio:typeof AudioContext,secure:isSecureContext,mediaDevices:typeof navigator.mediaDevices}));
  window.__mic = { calls: 0, deny: false, gain: null };"""),
])
