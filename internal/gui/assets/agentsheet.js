// Loaded when agent Details or MCP calls first opens. Its height follows the iOS
// curve, with the contents fading in from a little above their final place.
window.agentSheet = function (box, open, done) {
  if (!box || !box.animate || calm()) { done?.(); return; }
  // Font-cap row markers change the natural height; measure after they land.
  settleRows(rowObserver.takeRecords());
  const cs = getComputedStyle(box);
  const full = { height: box.offsetHeight + "px", paddingTop: cs.paddingTop, paddingBottom: cs.paddingBottom, marginTop: cs.marginTop, marginBottom: cs.marginBottom, borderTopWidth: cs.borderTopWidth, opacity: 1 };
  const none = { height: "0px", paddingTop: "0px", paddingBottom: "0px", marginTop: "0px", marginBottom: "0px", borderTopWidth: "0px", opacity: 0 };
  box.style.overflow = "hidden";
  const run = box.animate(open ? [none, full] : [full, none], { duration: open ? 320 : 220, easing: IOS_EASE, fill: open ? "none" : "forwards" });
  for (const c of box.children) c.animate(open ? [{ opacity: 0, transform: "translateY(-6px)" }, { opacity: 1, transform: "none" }] : [{ opacity: 1 }, { opacity: 0 }], { duration: open ? 280 : 150, delay: open ? 40 : 0, easing: open ? IOS_EASE : "ease-out", fill: "backwards" });
  run.onfinish = () => { if (open) box.style.overflow = ""; done?.(); };
  run.oncancel = run.onfinish;
};
