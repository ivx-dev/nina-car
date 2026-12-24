// nina-ui.js: her screens' look, owned by her page (the user, 2026-12-08: "plugins give only the graphical elements and
// aligned card structure, the styling and card positioning is handled in the main page"). One stylesheet every card
// adopts (her own and her plugins'), and the catalog of its elements by name: a card's content is built from these and
// brings no style of its own. nina-live docs/design/plugin-cards.md: the contract; catalog.html shows each element.
//
//   import { sheet, adopt, CATALOG } from "./nina-ui.js"     (a plugin's module: window.Nina.ui)
//   adopt(root)            a card's shadow root: her sheet first, then the card's own <style> blocks (moved into adopted
//                          sheets, in their order: the cascade as before), shared between cards of the same style
//   sheet                  her sheet (a CSSStyleSheet): her page may change it (sheet.replaceSync), every card follows
//   mount(host, html)      a card's shadow root (made once) and its markup, her sheet adopted (adopt); returns the root
//   Base                   a card in her frame (window.Nina.Base): this.frame(scene, frames, icon, title, sub) builds
//                          ha-card, the scene's frames, the head, and returns .content; this.scene(name, frames) plays one;
//                          its icon's tap: this.open() (the card large; a card may override it)
//   expand(tag, conf)      a card opened large over her page (nina-expand.js), as a tap on a card's icon does
//   headButtons(head, bs)  a card's facilities in its head (nina-live docs/design/google-panels.md): each {name, title,
//                          icon, card: [tag, conf], module} a button.NAME opening that panel large, or {…, href} an a.NAME
//                          to Google's app in its own window
//   panelHead(card, o)     a panel's one head, in Base's frame: {label, title, search, open}: the small capital label
//                          over the title, its search, ↗ (a.open, its app in its own window), × (button.close); → the search
//   ASSETS                 her www's path (scenes/, icons)

// SCROLL: her thin scrollbar, on everything that overflows (the weather graph's, the user 2026-12-02; every card's from
// the start, 2026-12-09), for a scope ("": a shadow root's everything; "#nina-expand": the large view's)
export const SCROLL = (scope = "") => `
  ${scope ? `${scope}, ${scope} *` : "*"} { scrollbar-width: thin; scrollbar-color: rgba(255,255,255,.22) transparent; }
  ${scope} ::-webkit-scrollbar { width: 6px; height: 6px; } ${scope} ::-webkit-scrollbar-track { background: transparent; }
  ${scope} ::-webkit-scrollbar-thumb { background: rgba(255,255,255,.18); border-radius: 3px; }`;

// her card's frame and its elements (moved from nina-cards.js's SCHEME)
export const CSS = `${SCROLL()}
  :host { display: block; }
  ha-card { display: block; position: relative; overflow: hidden; padding: 14px 16px; color: #fff; background: #14100e; border: 0;
            --primary-text-color: #fff; --secondary-text-color: rgba(255,255,255,.78); }
  ha-card * { text-shadow: 0 1px 3px rgba(0,0,0,.65); }
  .bg { position: absolute; inset: 0; pointer-events: none; }
  .bg img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; object-position: var(--focus, 50% 30%);
            opacity: 0; transform: scale(1.06); transition: opacity 1.6s ease, transform 9s ease-out; }
  .bg img.nina-shown { opacity: 1; transform: scale(1); } /* the frame's own names: nina-…, never a card's (a card's "on" hid its scene, 2026-12-09) */
  .bg::after { content: ""; position: absolute; inset: 0;
               background: linear-gradient(to bottom, rgba(10,8,7,.86) 0, rgba(10,8,7,.55) 45%, rgba(10,8,7,.35) 100%); }
  .body { position: relative; }
  /* a card whose slot limits its height (--card-max-height: the slot's, for its content): its head stays, its content
     scrolls, thin (the user, 2026-12-09: "whenever card is, if it's overflow, I should be able to scroll") */
  .body { display: flex; flex-direction: column; max-height: var(--card-max-height, none); }
  /* no overscroll-behavior: contain here (the user, 2026-12-16: "sliding finger and nothing happens" in Settings):
     Chrome keeps a swipe that starts in a box of overflow auto and contain in it even when the box has nothing to
     scroll, so a finger on any card's content moved no page (the emulator, by DevTools: 4 of 5 swipes held; with
     auto, 5 of 5 scrolled her Settings). A card that scrolls inside gives the page its swipe at its end. */
  .content { min-height: 0; overflow-y: auto; }
  .content > :first-child, .content > [hidden]:first-child + * { margin-top: 0; } /* the head's gap above it, as when their margins met */
  /* a card its page fills (data-fill: the one card of its page, its host a flex column the page's height): its height
     the page's, whatever its own; its head stays, its content scrolls (the page does not: the user, 2026-12-09) */
  :host([data-fill]) > ha-card { flex: 1; height: auto !important; min-height: 0 !important; box-sizing: border-box;
                                 display: flex !important; flex-direction: column; } /* a card's own display (block) gives way */
  :host([data-fill]) .body { flex: 1; min-height: 0; max-height: none; }
  :host([data-fill]) .content { flex: 1; overscroll-behavior: contain; } /* its page does not scroll: nothing to pass on to */
  .head { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; }
  .icon { width: 38px; height: 38px; border-radius: 50%; display: grid; place-items: center; background: rgba(0,0,0,.38); }
  .title { font-weight: 600; font-size: 1.1em; } .sub { font-size: .85em; color: rgba(255,255,255,.78); }
  .row { display: flex; align-items: center; gap: 10px; margin: 8px 0; }
  .row label { width: 110px; flex: none; color: rgba(255,255,255,.8); font-size: .92em; }
  input, select { flex: 1; min-width: 0; font: inherit; color: #fff; background: rgba(0,0,0,.4); border: 1px solid rgba(255,255,255,.25);
                  border-radius: 10px; padding: 7px 10px; }
  /* a choice: a box or a round one with its words, not a field (2026-12-09) */
  label.choice { display: inline-flex; align-items: center; gap: 6px; cursor: pointer; }
  .row > label.choice { width: auto; flex: none; color: inherit; }
  /* a box or a round one is its own size, in her colour, wherever it is (not stretched as a field: 2026-12-09) */
  input[type=radio] { flex: none; width: 16px; height: 16px; margin: 0; padding: 0; accent-color: #d97757; }
  /* a list drawn as her fields are, not the engine's own control: WPE (cog, the Pi's kiosk) drew it white under her
     white words, whatever its background (2026-12-09); the arrow is ours, the native one goes with the appearance */
  select { appearance: none; -webkit-appearance: none; padding-right: 30px; background-repeat: no-repeat;
           background-position: right 11px center; background-size: 12px 8px;
           background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 12 8'%3E%3Cpath d='M1 1l5 5 5-5' fill='none' stroke='%23fff' stroke-opacity='.8' stroke-width='1.8' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E"); }
  select option { color: #000; }
  input[type=range] { padding: 0; accent-color: #d97757; }
  .val { width: 46px; text-align: right; font-variant-numeric: tabular-nums; }
  button { font: inherit; border: 0; border-radius: 999px; padding: 8px 16px; background: #d97757; color: #fff; cursor: pointer; }
  button.ghost { background: rgba(0,0,0,.4); }
  .dndspan { flex-wrap: wrap; }
  .dndspan input { flex: none; }
  .dndspan input[type=time] { font: inherit; color: inherit; background: rgba(0,0,0,.4); border: 1px solid rgba(255,255,255,.25); border-radius: 8px; padding: 6px 8px; color-scheme: dark; }
  .dndspan .days { display: inline-flex; gap: 4px; }
  .dndspan button.day { min-width: 34px; padding: 6px 0; border-radius: 17px; background: rgba(0,0,0,.4); opacity: .55; }
  .dndspan button.day[aria-pressed=true] { background: rgba(255,255,255,.28); opacity: 1; }
  .dndspan button.rm { padding: 6px 10px; }
  .note { font-size: .8em; color: rgba(255,255,255,.65); margin-top: 6px; }
  .list { max-height: var(--list-height, 300px); overflow-y: auto; }
  .item { display: flex; gap: 10px; padding: 7px 0; border-bottom: 1px solid rgba(255,255,255,.1); }
  .item .when { width: 46px; flex: none; color: rgba(255,255,255,.6); font-size: .82em; font-variant-numeric: tabular-nums; }
  .item .what { flex: 1; } .item .what b { font-weight: 600; } .item .what div { font-size: .88em; color: rgba(255,255,255,.8); }
  .pill { display: inline-block; font-size: .72em; padding: 1px 8px; border-radius: 999px; background: rgba(255,255,255,.18); margin-left: 6px; }
  .pill.open { background: #d97757; } .pill.ruled, .pill.ok { background: #5d8a5b; }
  /* a switch: on or off at a tap. Her one look for it, whoever's card (the user, 2026-12-09: checkboxes were not
     organic beside it): a button.switch (.on), and every checkbox, drawn the same (its knob a circle in its background,
     sliding); firm (!important): a card's own old checkbox size gives way */
  button.switch, input[type=checkbox] { appearance: none !important; -webkit-appearance: none !important; position: relative;
    box-sizing: border-box; width: 38px !important; height: 22px !important; min-width: 38px; border: 0 !important;
    border-radius: 11px !important; margin: 0; padding: 0 !important; flex: none; cursor: pointer; vertical-align: middle;
    background: radial-gradient(circle, #fff 7.5px, transparent 8px) 0 0 / 22px 22px no-repeat, rgba(255,255,255,.25) !important;
    transition: background-position .3s, background-color .3s; }
  button.switch.on, input[type=checkbox]:checked { background-position: 16px 0 !important; background-color: #d97757 !important; }
  button.switch:disabled, input[type=checkbox]:disabled { opacity: .5; cursor: default; }
  button.switch:focus-visible, input[type=checkbox]:focus-visible { outline: 2px solid #f0a37f; outline-offset: 2px; }
  .head > button.switch { margin-left: auto; }
  .warn { color: #f0b08a; } /* a caution in her words: what leaves the device, what costs */
  /* a plugin's card as data (nina-tree.js): its heading, its words in a row, its warning style, a list item's mark and
     action, a result in error, an image, a code to scan */
  h4 { margin: 10px 0 2px; font-weight: 600; font-size: .95em; } .row .u { opacity: .75; } .note.err { color: #f0a08a; }
  ha-card.alert .title { color: #f0a08a; } .item.over { background: rgba(180,40,30,.45); border-radius: 8px; }
  .item.chosen .what b { text-decoration: underline; } .item > button { align-self: center; }
  img.image { max-width: 100%; border-radius: 8px; } .code { display: flex; flex-direction: column; align-items: center; gap: 6px; margin: 6px 0; }
  .code[hidden] { display: none; } .code img { width: 220px; height: 220px; image-rendering: pixelated; background: #fff; padding: 8px; border-radius: 8px; }
  .code .ctext { word-break: break-all; font-size: .8em; opacity: .8; }
  [hidden] { display: none !important; } /* hidden whatever its display (a flex label, a row) */
  .empty { color: rgba(255,255,255,.7); padding: 12px 0; }
  /* a card's facilities in its head (headButtons) */
  .head .hbs { display: flex; gap: 6px; margin-left: auto; } .head .hbs:empty { display: none; }
  .head .hb { display: grid; place-items: center; width: 34px; height: 34px; padding: 0; border-radius: 50%; border: 0;
              background: rgba(0,0,0,.42); color: #fff; cursor: pointer; --mdc-icon-size: 18px; text-decoration: none; }
  .head .hb:hover { background: #d97757; }
  /* a panel's one head (panelHead) */
  .head .label { font-size: .68em; letter-spacing: .09em; text-transform: uppercase; opacity: .7; }
  .head.panel > div:nth-child(2) { flex: 1; min-width: 0; }
  .head.panel input[type=search] { flex: 0 1 180px; padding: 5px 10px; }
  .head a.open, .head button.close { flex: none; display: grid; place-items: center; width: 32px; height: 32px; padding: 0;
    border-radius: 50%; background: rgba(0,0,0,.4); color: #fff; text-decoration: none; font-size: 15px; line-height: 1; }`;

// the catalog: each element by its name (its selector), what it is for, and its markup (catalog.html draws each)
export const CATALOG = [
  // the frame: her page's (Nina.Base.frame builds it from the card's scene, icon, title and subtitle)
  { name: "card", selector: "ha-card", part: "frame", what: "the card: her dark ground, its padding, white text" },
  { name: "scene", selector: ".bg", part: "frame", what: "the card's background: a scene's frames, darkened at the top (its own class names: nina-…, never a card's)" },
  { name: "head", selector: ".head .icon .title .sub", part: "frame", what: "the card's head: its icon (a tap opens it large), title and subtitle" },
  { name: "content", selector: ".content", part: "frame", what: "where a card's own elements go" },
  // the content: a card's own, from these only
  { name: "row", selector: ".row > label", what: "a line of a form: its label, then its controls",
    html: `<div class="row"><label>Warn at</label><input type="number" value="80"><span>°C</span></div>` },
  { name: "field", selector: "input, select", what: "a text, number, URL or secret field; a choice",
    html: `<div class="row"><label>Address</label><input placeholder="192.0.2.10"></div><div class="row"><label>Room</label><select><option>living room</option></select></div>` },
  { name: "slider", selector: 'input[type=range] + .val', what: "a value on a scale, its number beside it",
    html: `<div class="row"><label>Calm</label><input type="range" min="0" max="1" step=".1" value=".6"><span class="val">0.6</span></div>` },
  { name: "toggle", selector: "input[type=checkbox]", what: "on or off, saved with its form (drawn as her switch)",
    html: `<div class="row"><label>Supervise</label><input type="checkbox" checked><span>watch its temperature</span></div>` },
  { name: "choice", selector: "label.choice > input[type=radio|checkbox]", what: "one of a few options, or one that may be on, with its words",
    html: `<div class="row"><label>Where</label><label class="choice"><input type="radio" name="w" checked> this machine</label><label class="choice"><input type="radio" name="w"> Google</label></div>` },
  { name: "switch", selector: "button.switch, button.switch.on", what: "on or off at once, at a tap (in a row, or in the head)",
    html: `<div class="row"><label>Narration</label><button class="switch on" aria-label="narration on or off"></button></div>` },
  { name: "warn", selector: ".warn", what: "a caution in her words: what leaves the device, what may cost",
    html: `<div class="note">Google: Gemma, with your own key. <span class="warn">What her rules did then goes to Google.</span></div>` },
  { name: "button", selector: "button, button.ghost", what: "an action; ghost: a second one beside it",
    html: `<div class="row"><button>Save</button><button class="ghost">Read now</button></div>` },
  { name: "note", selector: ".note", what: "a small explanation or a result under the controls",
    html: `<div class="note">Saved. She reads it every 30 seconds.</div>` },
  { name: "list", selector: ".list > .item > .when + .what", what: "a list of things with a time, scrolling past its height",
    html: `<div class="list"><div class="item"><div class="when">09:12</div><div class="what"><b>light</b><div>the kitchen light on</div></div></div><div class="item"><div class="when">09:30</div><div class="what"><b>radio</b><div>a station</div></div></div></div>` },
  { name: "pill", selector: ".pill, .pill.open, .pill.ruled, .pill.ok", what: "a state beside a name",
    html: `<div>a surprise <span class="pill open">open</span> <span class="pill ruled">ruled</span> <span class="pill">taken</span> · a key <span class="pill ok">set</span></div>` },
  { name: "empty", selector: ".empty", what: "nothing to show yet",
    html: `<div class="empty">Nothing yet.</div>` },
  // a plugin's card as data (nina-tree.js; fsttm-live panel.proto Card): these too
  { name: "heading", selector: "h4", what: "a part of a card, its name", html: `<h4>Its sensors</h4>` },
  { name: "text", selector: ".row .u", what: "words in a row, after its controls",
    html: `<div class="row"><label>Every</label><input type="number" value="30"><span class="u">seconds between readings</span></div>` },
  { name: "image", selector: "img.image", what: "a picture of the plugin's", html: `<div class="empty">(an image)</div>` },
  { name: "code", selector: ".code > img + .ctext", what: "a code to scan, and its text (sent apart: a pairing)",
    html: `<div class="note">shown while a pairing is open</div>` },
];

export const sheet = new CSSStyleSheet();
sheet.replaceSync(CSS);

const sheets = new Map(); // a card's own style, by its text: one sheet for every card of that style
const own = (text) => {
  let s = sheets.get(text);
  if (!s) { s = new CSSStyleSheet(); s.replaceSync(text); sheets.set(text, s); }
  return s;
};

// adopt: her sheet first, then the root's <style> blocks as adopted sheets in their order (removed from the root)
export function adopt(root) {
  const styles = [...root.querySelectorAll("style")];
  root.adoptedStyleSheets = [sheet, ...styles.map((s) => own(s.textContent))];
  styles.forEach((s) => s.remove());
  return root;
}

export const ASSETS = new URL(".", import.meta.url).pathname;
const EXPAND = import(new URL(`nina-expand.js?v=m${Math.floor(Date.now() / 60000)}`, import.meta.url)); // its own version: fresh each minute, like nina-boot's

// mount: the host's shadow root (made once), its markup (a card drawn again: replaced), her sheet first
export function mount(host, html) {
  const root = host.shadowRoot || host.attachShadow({ mode: "open" });
  root.innerHTML = html;
  return adopt(root);
}

// expand: a card opened large over her page; an element given as it is, else made from its tag and config
export async function expand(tag, conf, opts) {
  const x = await EXPAND;
  return x.expand(typeof tag === "string" ? x.card(tag, conf) : tag, opts);
}

const escAttr = (x) => String(x ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

// headButtons: a card's facilities in its head (before its last controls): her panels opened large, Google's apps outside
export function headButtons(head, buttons) {
  if (!head || !(buttons || []).length) return;
  let box = head.querySelector(".hbs");
  if (!box) { box = document.createElement("span"); box.className = "hbs"; head.append(box); }
  for (const b of buttons) {
    const name = String(b.name || "").replace(/[^a-z0-9-]/g, ""), x = document.createElement(b.href ? "a" : "button");
    x.className = `hb ${name}`; x.title = b.title || name; x.setAttribute("aria-label", x.title);
    x.innerHTML = `<ha-icon icon="${escAttr(b.icon || "mdi:open-in-new")}"></ha-icon>`;
    if (b.href) { x.href = b.href; x.target = "_blank"; x.rel = "noopener"; x.addEventListener("click", (e) => e.stopPropagation()); }
    else {
      x.type = "button";
      x.addEventListener("click", async (e) => {
        e.stopPropagation();
        await import(new URL(b.module || "nina-panels.js", import.meta.url));
        const [tag, conf] = b.card;
        expand(tag, { ...(conf || {}), expanded: true });
      });
    }
    box.append(x);
  }
}

// openOutside: a link's tap where the page runs in an app with a bridge that opens links outside it (app.open): opened
// there, not in the page's place; elsewhere the browser's own (a new window).
export function openOutside(e, app) {
  if (!app || typeof app.open !== "function") return false;
  e.preventDefault();
  app.open(e.currentTarget.href);
  return true;
}

// panelHead: a panel's one head in Base's frame (the label over the title, its search, ↗, ×); returns its search field
export function panelHead(card, { label, title, search, open }) {
  const r = card.root, t = r.querySelector(".title"), h = r.querySelector(".head");
  h.classList.add("panel");
  t.insertAdjacentHTML("beforebegin", `<div class="label">${escAttr(label)}</div>`);
  t.textContent = title;
  r.querySelector(".sub")?.remove();
  if (search) h.insertAdjacentHTML("beforeend", `<input type="search" placeholder="${escAttr(search)}" aria-label="${escAttr(search)}">`);
  if (open) h.insertAdjacentHTML("beforeend", `<a class="open" href="${escAttr(open)}" target="_blank" rel="noopener" title="Open in Google, in its own window" aria-label="Open in Google">↗</a>`);
  // in an app's web view (Nina Pocket: its bridge NinaApp) a new window is no window: the link would take her page's
  // place. There ↗ opens it outside, by the device's intent (Google's own app where one takes it, else the browser).
  h.querySelector("a.open")?.addEventListener("click", (e) => openOutside(e, window.NinaApp));
  h.insertAdjacentHTML("beforeend", `<button class="close" type="button" title="Close" aria-label="Close">×</button>`);
  h.querySelector("button.close").addEventListener("click", () => closeLarge(card));
  requestAnimationFrame(() => oneClose(card)); // opened large: its head's × is the only one
  return h.querySelector("input[type=search]");
}

// oneClose: a panel opened large keeps one ×, its head's: the overlay's own ✕ is hidden (it still closes, as
// closeLarge clicks it; Escape and the backdrop close as before)
function oneClose(card) {
  const n = largeOf(card);
  const x = n?.querySelector(".bar button:last-child");
  if (x) x.hidden = true;
}

function largeOf(card) {
  let n = card;
  while (n && n.id !== "nina-expand") n = n.parentNode || n.host;
  return n;
}

// closeLarge: the card opened large (nina-expand) closed as its ✕ does; a card on a page: nothing to close
function closeLarge(card) {
  const n = largeOf(card);
  if (!n) return;
  n.querySelector(".bar button:last-child")?.click();
  setTimeout(() => n.isConnected && n.remove(), 400);
}

// sceneImg: a scene's frame as an image for a background of width px: its small copy (600 px wide, tools/scene-small.sh)
// or the full picture (1122 px), whichever that width needs at the screen's density; a picture is decoded whole, and a
// full one for a banner held 6 MB of the Fire 7's GPU (2026-12-16)
export function sceneImg(base, width) {
  const im = document.createElement("img");
  im.srcset = `${base}.sm.webp 600w, ${base}.webp 1122w`;
  im.sizes = `${Math.max(1, Math.ceil(width || 600))}px`;
  im.src = `${base}.webp`;
  im.alt = "";
  return im;
}

// Base: a card in her frame (her own cards and her plugins'): a scene's frames (the first, a pause, the next), a head
// (its icon opens the card large), its content. A card's own style, if any, is its css getter (moved into an adopted
// sheet after hers); a plugin's card brings none (nina-live docs/design/plugin-cards.md).
export class Base extends HTMLElement {
  frame(scene, frames, icon, title, sub) {
    this.sceneName = null;
    this.root = mount(this, `<style>${this.css || ""}</style><ha-card><div class="bg"></div><div class="body">
      <div class="head"><div class="icon"><ha-icon icon="${icon}"></ha-icon></div><div><div class="title">${title}</div><div class="sub">${sub || ""}</div></div></div>
      <div class="content"></div></div></ha-card>`);
    const card = this.root.querySelector("ha-card");
    if (this.c?.focus) card.style.setProperty("--focus", this.c.focus);
    if (this.c?.expanded) card.style.minHeight = "min(70vh, 520px)"; // opened large: large
    if (!this.c?.expanded) { // a single click on its icon: the card large
      const ic = this.root.querySelector(".icon");
      ic.style.cursor = "pointer"; ic.title = "Open large";
      ic.addEventListener("click", (e) => { e.stopPropagation(); this.open(); });
    }
    this.scene(scene, frames);
    return this.root.querySelector(".content");
  }
  // scene: the background's frames, played (the first, a pause, the next); the same scene: kept
  scene(name, frames) {
    if (!name || name === this.sceneName) return;
    this.sceneName = name;
    const bg = this.root.querySelector(".bg");
    (this.tSteps || []).forEach(clearTimeout);
    bg.querySelectorAll("img").forEach((im) => { im.classList.remove("nina-shown"); setTimeout(() => im.remove(), 1700); });
    const imgs = [];
    for (let i = 1; i <= (frames || 2); i++) {
      const im = sceneImg(`${ASSETS}scenes/${name}/${i}`, bg.getBoundingClientRect().width); bg.appendChild(im); imgs.push(im);
    }
    requestAnimationFrame(() => imgs[0].classList.add("nina-shown"));
    this.tSteps = imgs.slice(1).map((im, i) => setTimeout(() => imgs.forEach((x) => x.classList.toggle("nina-shown", x === im)), (i + 1) * 4000));
  }
  // open: the card large (its icon's tap); a card may open a fuller one of its own
  open() { return expand(this.localName, { ...this.c, expanded: true, list_height: "62vh" }); }
  set hass(h) { this._hass = h; }
  getCardSize() { return 4; }
}

// A press seen: a button shows the other colour for a moment (PRESS_MS), then its own again (the user, 2026-12-10: Save
// and Read now, her settings' gear, gave no sign of the press). Her orange ones turn gray, every other one (gray,
// glass, an icon) turns orange. A switch is not flashed: on or off is its sign (button.switch, mic and voice
// [data-p], a day [aria-pressed]). Inline and !important, so a button in any card's shadow root or none takes it;
// one listener for each page that loads this sheet (her shell, her settings' frame).
export const PRESS_MS = 30; // the user, 2026-12-10: with the screen's redraw it is seen long enough (cog, a WebView)
const ORANGE = "rgb(217, 119, 87)", GRAY = "rgb(112, 112, 112)";
export function pressed(b) {
  if (!b || b.disabled || b.classList.contains("switch") || b.hasAttribute("data-p") || b.hasAttribute("aria-pressed")) return;
  clearTimeout(b.ninaPress);
  if (!b.ninaPress) b.ninaWas = getComputedStyle(b).backgroundColor; // its own colour, not a flash's
  b.style.setProperty("background-color", b.ninaWas === ORANGE ? GRAY : ORANGE, "important");
  b.ninaPress = setTimeout(() => { b.style.removeProperty("background-color"); b.ninaPress = 0; }, PRESS_MS);
}
if (typeof document !== "undefined" && !window.ninaPressSeen) {
  window.ninaPressSeen = true;
  // the engine's own tap mark off (Android's WebView drew a blue square over a tapped button): inherited, so every
  // card's shadow root below takes it from the page's root
  document.documentElement.style.setProperty("-webkit-tap-highlight-color", "transparent");
  document.addEventListener("click", (e) => pressed(e.composedPath().find((el) => el instanceof HTMLButtonElement)), true);
}
