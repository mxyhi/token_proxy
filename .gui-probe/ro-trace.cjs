const { webkit } = require("playwright");
const launch = webkit.launch.bind(webkit);
webkit.launch = async (...args) => {
 const browser = await launch(...args), context = browser.newContext.bind(browser);
 browser.newContext = async (...args) => {
  const ctx = await context(...args);
  await ctx.addInitScript(() => {
   const Native = window.ResizeObserver, recent = [];
   window.ResizeObserver = class extends Native { constructor(cb) { super((es, obs) => {
    recent.push({at:performance.now(),fn:cb.toString().slice(0,700),entries:es.map(e=>({el:e.target.tagName+"#"+e.target.id+"."+e.target.className,w:e.contentRect.width,h:e.contentRect.height}))});
    if(recent.length>25)recent.shift(); cb(es,obs);
   }); }};
   addEventListener("error",e=>{if(/ResizeObserver loop/.test(e.message)) console.log("[DEBUG-ro-v142]"+JSON.stringify(recent));});
  });
  ctx.on("page",page=>page.on("console",m=>{if(m.text().startsWith("[DEBUG-ro-v142]")) console.log(m.text());}));
  return ctx;
 };
 return browser;
};
