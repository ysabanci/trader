// Tips: a small label that says what a thing is, a moment after the pointer
// rests on it. The browser's own title tooltip waits about a second and
// cannot be styled, so every element with a title gets this one instead; the
// chart asks for one by position for what it paints on its canvas.

const DELAY = 250;

let box = null;
let timer = 0;
let owner = null;      // the element whose tip is showing or pending
let canvasText = "";   // the text the chart asked for, while it applies

function node() {
  if (!box) {
    box = document.createElement("div");
    box.className = "tip";
    box.setAttribute("role", "tooltip");
    box.hidden = true;
    document.body.append(box);
  }
  return box;
}

function place(x, y) {
  const b = node();
  const pad = 8;
  const w = b.offsetWidth, h = b.offsetHeight;
  let left = x - w / 2, top = y + 16;
  if (top + h > innerHeight - pad) top = y - h - 12;
  left = Math.max(pad, Math.min(innerWidth - w - pad, left));
  b.style.left = `${Math.round(left)}px`;
  b.style.top = `${Math.round(top)}px`;
}

function show(text, x, y) {
  const b = node();
  b.textContent = text;
  b.hidden = false;
  place(x, y);
}

// While a tip is up its element may be given another title: one that goes with the
// price, or the same again. Left there it would bring the browser's own tooltip
// over this one, so it is taken in as the first was, and read at once.
let retitled = null; // watches the owner (initTips)
function retitle() {
  if (!owner?.hasAttribute("title")) return;
  const text = tipOf(owner);
  if (!text) hideTip();
  else if (box && !box.hidden) box.textContent = text;
}

export function hideTip() {
  clearTimeout(timer);
  retitled?.disconnect();
  owner = null;
  canvasText = "";
  if (box) box.hidden = true;
}

// tipAt shows text for something painted on a canvas at the pointer, or
// hides the tip when text is empty. The chart calls it as the pointer moves.
export function tipAt(text, x, y) {
  if (owner) return; // an element's tip wins
  if (!text) {
    if (canvasText) hideTip();
    return;
  }
  if (text === canvasText) { place(x, y); return; }
  canvasText = text;
  clearTimeout(timer);
  timer = setTimeout(() => { if (canvasText === text) show(text, x, y); }, DELAY);
}

// The element's own title moves into data-tip, so the browser's tooltip does
// not appear on top of this one; screen readers keep the aria-label.
function tipOf(el) {
  if (el.hasAttribute("title")) {
    const t = el.getAttribute("title");
    el.removeAttribute("title");
    if (t) {
      el.dataset.tip = t;
      if (!el.hasAttribute("aria-label") && !el.textContent.trim()) el.setAttribute("aria-label", t);
    } else delete el.dataset.tip;
  }
  return el.dataset.tip || "";
}

export function initTips() {
  retitled = new MutationObserver(retitle);
  document.addEventListener("pointerover", (ev) => {
    if (ev.pointerType === "touch") return;
    const el = ev.target.closest?.("[title], [data-tip]");
    if (!el || el === owner) return;
    const text = tipOf(el);
    if (!text) return;
    hideTip();
    owner = el;
    retitled.observe(el, { attributes: true, attributeFilter: ["title"] });
    const x = ev.clientX, y = ev.clientY;
    timer = setTimeout(() => {
      if (owner !== el || !el.isConnected) return;
      const r = el.getBoundingClientRect();
      // Under the control, centred, like a toolbar's tips; a big element
      // (a table cell, a row) gets it at the pointer instead.
      if (r.width < 260 && r.height < 60) show(text, r.left + r.width / 2, r.bottom - 8);
      else show(text, x, y);
    }, DELAY);
  });
  document.addEventListener("pointerout", (ev) => {
    if (!owner) return;
    if (ev.relatedTarget && owner.contains(ev.relatedTarget)) return;
    hideTip();
  });
  for (const type of ["pointerdown", "keydown", "wheel"]) document.addEventListener(type, hideTip, { capture: true, passive: true });
  addEventListener("blur", hideTip);
}
