// Nina's domain card (acasa ha-ui, 2026-11-25; the user's design 2: the Codex scenes as the
// backgrounds of Home Assistant cards, not over Nina's face, whose one face stays hers). Any card
// (config: card) framed in Nina's look: the domain's scene faint behind it, its icon and title.
// When Nina uses the domain (her panel's tool events: tools), the card blooms: the scene comes up,
// its frames turn, her words as the caption; then it collapses back into the icon, which keeps a mark
// (a timer: its countdown until it rings).
//
//   type: custom:nina-domain-card
//   scene: timers            # www/nina/scenes/<scene>/<n>.webp (scenes.json: frames, tools)
//   title: Timers
//   icon: mdi:timer-sand
//   card: {…}                # optional: the Home Assistant card inside
//   swatches: [{name: warm, color: "#f6c27a", say: "make the bedroom light warm white"}]  # optional
//   countdown: true          # a timer's minutes (the tool's args) counted down on the icon
//   height: 180px            # optional
//   compact: true            # no header row: the icon small in the corner (a crowded page)
//   focus: "15% 20%"         # the crop's centre (object-position): a small card shows the scene's object
//   entities: [light.bedroom_led]  # their changes bloom it too (the domain used from Home Assistant, not by Nina)
//   view_else: "^(calendar|list|todo)"  # her own screens: the lines shown when none matches view (a host older than it)
//   view: "^(calendar|list|todo)"  # her own screens (no Home Assistant): her context lines whose keys match, as
//                            # the card's content (her panel's view event: the weather, the agenda, the timers, the players)
//   inside: [nina-weather-card, {}]  # her own screens: one of her cards as the content, in this frame (her words on top
//                            # when she uses the domain), instead of the lines
//   bare: true               # inside another card's frame (her face card's radio, in her app and on a narrow screen):
//                            # no scene, icon or title of its own; what plays, its controls, its search and stations
//   controls_only: true      # her own screens: only its controls and, in its subtitle, what plays (the Radio on Home: the
//                            # user, 2026-12-05); opened large (a tap on its icon or title) it has its lines and stations
//   collapsible: true        # a glyph in its corner folds the card to its head and controls, and opens it again (a
//                            # touch screen: the Radio card on Home, the user, 2026-12-04); remembered on this screen
//   buttons: [{name: tasks, title: Tasks, icon: mdi:…, card: [nina-tasks-card, {}]}, {name: mail, …, href: https://…}]
//                            # her own screens: buttons in its head, each opening one of her panels large (nina-panels.js:
//                            # nina-live docs/design/google-panels.md), or a link in its own window; button.NAME / a.NAME
//   expand_inside: [nina-weather-card, {}]  # her own screens: the card opened large holds this card of hers instead of
//                            # the lines (the user, 2026-12-02: the weather's tap opens the same graph as its tab, in this frame)
import { who } from "./nina-who.js";
import { Base, expand, headButtons, sceneImg } from "./nina-ui.js";
// one event stream to her panel per page, shared by all of Nina's modules (a browser keeps six
// connections to a host: a stream each, on two pages, left none for her panel's other requests)
import { port, panelOf } from "./nina-port.js"; // how her screens reach her panel: the only transport
const ninaStream = (panel) => port(panel).stream(); // her panel's one stream a page (nina-port.js)
const ASSETS = new URL(".", import.meta.url).pathname;
const SCENES = fetch(`${ASSETS}scenes/scenes.json`).then((r) => r.json()).catch(() => ({ frames: {}, tools: {}, events: {} }));

// one connection to Nina's panel for every domain card on the page
const bus = window.__ninaDomainBus || (window.__ninaDomainBus = {
  cards: new Set(), started: false, panel: panelOf(),
  start() {
    if (this.started) return;
    this.started = true;
    ninaStream(this.panel).addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev === "tool") this.cards.forEach((c) => c.cue(e));
      if (e.ev === "view") { this.view = e.lines || []; this.cards.forEach((c) => c.showView()); }
    });
    port(this.panel).state().then((s) => { // the last one, sticky on her panel
      if (!this.view && s.facts?.view) { this.view = s.facts.view.lines || []; this.cards.forEach((c) => c.showView()); }
    }).catch(() => {});
  },
});

// comingRow: one thing coming as her Agenda shows it (her panel's coming.nina line, nina-live app/coming.go: one list by
// time, the user's "what's coming"): its kind's glyph, its words, and when (a time today, "tomorrow 10:00", a weekday; a
// task's due day; a running timer's time left, counted down: live).
export function comingRow(it, now = Date.now()) {
  const at = it.at ? new Date(it.at) : null, ok = at && !isNaN(at) && at.getFullYear() > 2000;
  const glyph = { event: "▣", task: "☐", timer: "⏱", routine: "↻" }[it.kind] || "•";
  if (!ok) return { glyph, text: it.text, when: "", live: false };
  const day = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const n = Math.round((day(at) - day(new Date(now))) / 864e5);
  const dayWord = n === 0 ? "" : n === 1 ? "tomorrow" : at.toLocaleDateString([], { weekday: "short" });
  const hm = at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const left = (ms) => { const s = Math.max(0, Math.round(ms / 1000)); return s >= 3600 ? `${Math.floor(s / 3600)} h ${String(Math.floor(s / 60) % 60).padStart(2, "0")}` : `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`; };
  let when;
  if (it.kind === "timer" && it.live) when = left(at - now);
  else if (it.kind === "task") when = n === 0 ? "due today" : n === 1 ? "due tomorrow" : n < 0 ? "overdue" : "due " + at.toLocaleDateString([], { day: "numeric", month: "short" });
  else if (it.all_day) when = n <= 0 ? "today" : dayWord;
  else when = [dayWord, hm].filter(Boolean).join(" ");
  return { glyph, text: it.text, when, live: !!(it.kind === "timer" && it.live) };
}

// routineRow: one of her routines as her Routines card shows it (her panel's routines.nina line, nina-live
// routines.Host.Items): its name, when it starts and what it does, when it last ran, and what its buttons do. Her own
// (her character's day) can be turned off, never removed.
export function routineRow(it, now = Date.now()) {
  const t = it.last ? Date.parse(it.last) : NaN, ran = !isNaN(t) && t > 946684800000;
  const d = ran ? new Date(t) : null, today = ran && new Date(now).toDateString() === d.toDateString();
  const hm = ran ? `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}` : "";
  return {
    name: it.name + (it.hers ? " · hers" : ""),
    what: [it.when, it.text].filter(Boolean).join(": "),
    last: !ran ? "" : today ? `ran ${hm}` : `ran ${d.getDate()}.${d.getMonth() + 1}. ${hm}`,
    toggle: `${it.on ? "off" : "on"} ${it.id}`,
    remove: it.hers ? "" : `forget ${it.id}`,
  };
}

// radioWarning: a station that gave no sound, as one short line: its name cut to its first words (a directory's titles
// run to lines: "# TOP 100 DJ CHARTS - DJ REMIX & CHARTS RADIO @ TikTok…"), what happened in plain words, what to do.
export function radioWarning(w) {
  let name = String(w.station || "the station").replace(/^[#*\s]+/, "").split(/\s+[-|@:–]\s+|\s*[|@]\s*/)[0].trim();
  if (name.length > 26) name = name.slice(0, 25).trimEnd() + "…";
  const why = String(w.why || "");
  const what = /not found/.test(why) ? `${name}: not found`
    : /not reachable/.test(why) ? "The player is not answering"
    : /stalled|stopped|went quiet/.test(why) ? `${name} went silent`
    : `No sound from ${name}`;
  return /not reachable/.test(why) ? what : `${what} · ⏭ another`;
}

class NinaDomainCard extends Base {
  // her frame (nina-ui.js Base): the scene, the head (its badge, its fold), its content (her words, the swatches, the
  // lines); its own style: what is its own (the variants: compact, bare, tall; the scene's edges; its controls)
  get css() { return `
  /* Nina's card scheme (2026-11-25, the user: the scene is each card's background, the widgets on it
     transparent; no semi-transparent panels splitting the picture) */
  ha-card { padding: 12px 14px; box-sizing: border-box; min-height: 64px;
            --primary-text-color: #fff; --secondary-text-color: rgba(255,255,255,.78); --state-icon-color: #fff;
            --ha-card-background: transparent; --card-background-color: transparent; --ha-card-box-shadow: none;
            --ha-card-border-width: 0; --divider-color: rgba(255,255,255,.12);
            --bubble-main-background-color: transparent; --bubble-button-main-background-color: transparent;
            --bubble-media-player-main-background-color: transparent; --bubble-secondary-background-color: transparent;
            --bubble-main-buttons-background-color: transparent; --bubble-button-background-color: transparent;
            --bubble-icon-background-color: rgba(0,0,0,.35); --bubble-media-player-button-background-color: rgba(0,0,0,.35);
            --bubble-sub-button-background-color: rgba(0,0,0,.35); --bubble-select-main-background-color: transparent; }
  /* legible edges only: the picture stays whole in the middle */
  .bg::after { content: ""; position: absolute; inset: 0;
               background: linear-gradient(to bottom, rgba(10,8,7,.72) 0, rgba(10,8,7,.18) 28%, rgba(10,8,7,.12) 60%, rgba(10,8,7,.7) 100%); }
  .head { position: relative; margin-bottom: 0; } /* her Home frame: no gap under its head */
  ha-card.compact .body { position: static; } /* its head at the card's corner */
  .content > .caption:first-child { margin-top: 8px; }
  ha-card.expandable .icon, ha-card.expandable .title { cursor: pointer; }
  ha-card.expandable .icon:hover { background: #d97757; }
  .icon { position: relative; width: 38px; height: 38px; border-radius: 50%; flex: none; display: grid; place-items: center;
          background: rgba(0,0,0,.38); color: #fff; transition: background .6s, transform .6s; }
  .icon.mark { background: #d97757; }
  ha-card.bloom .icon { transform: scale(1.15); }
  .icon .badge { position: absolute; bottom: -6px; left: 50%; transform: translateX(-50%); font-size: 10px; font-weight: 600;
                 padding: 1px 6px; border-radius: 999px; background: #d97757; color: #fff; white-space: nowrap; text-shadow: none; }
  .icon .badge:empty { display: none; }
  .title { letter-spacing: .01em; }
  .fold { margin-left: auto; width: 44px; height: 44px; border-radius: 50%; border: 0; padding: 0; flex: none; display: none; place-items: center;
          cursor: pointer; color: #fff; background: rgba(0,0,0,.38); }
  .fold:active { transform: scale(.92); }
  ha-card.collapsible .fold { display: grid; }
  .sub { font-size: .85em; color: rgba(255,255,255,.8); }
  .caption { position: relative; margin-top: 8px; font-size: 1.05em; line-height: 1.35;
             max-height: 0; opacity: 0; overflow: hidden; transition: max-height .8s ease, opacity .8s ease; }
  ha-card.bloom .caption { max-height: 120px; opacity: 1; }
  .inner { position: relative; margin-top: 8px; }
  .inner:empty { display: none; margin: 0; }
  .mbtns { display: flex; gap: 10px; margin-top: 12px; }
  .mbtns button { width: 44px; height: 44px; border-radius: 50%; border: 0; padding: 0; display: grid; place-items: center; cursor: pointer;
    color: #fff; background: rgba(0,0,0,.45); backdrop-filter: blur(6px); }
    .mbtns button:disabled { opacity: .5; }
  .mbtns button.on { background: var(--nina-accent, #d9714e); }
  .mbtns button.play { background: var(--nina-accent, #d9714e); }
  .mbtns .gap { flex: 1; }
  .rwarn { margin-top: 8px; padding: 6px 10px; border-radius: 10px; background: rgba(160,60,30,.78); font-size: .9em;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rfind { display: flex; gap: 6px; margin-top: 10px; }
  .rfind input { flex: 1; min-width: 0; padding: 8px 12px; border-radius: 999px; border: 1px solid rgba(233,221,211,.25);
    background: rgba(20,16,14,.6); color: #f3eee8; font: inherit; }
  .rfind button { padding: 0 14px; border-radius: 999px; border: 0; background: rgba(0,0,0,.45); color: #fff; cursor: pointer; font: inherit; }
  .vl.stations .st { position: relative; }
  .rhead { display: flex; align-items: center; gap: 8px; margin-top: 10px; }
  .rhead .rclear { margin-left: auto; width: 30px; height: 30px; border-radius: 50%; border: 0; padding: 0; background: rgba(0,0,0,.45); color: #fff; cursor: pointer; }
  .vl.stations .fav { position: absolute; top: 4px; right: 6px; border: 0; background: none; color: #f3eee8; cursor: pointer;
    font-size: 1.05em; line-height: 1; padding: 2px; opacity: .55; }
  .vl.stations .fav.on { color: #f0c04c; opacity: 1; }
  .vl.stations .n { padding-right: 18px; }
  .vl { font-size: .92em; line-height: 1.35; margin: 4px 0; } .vl b { font-weight: 600; }
  ha-card.tall .vl { font-size: 1.02em; margin: 8px 0; }
  .vl.list { max-height: none; overflow: visible; } /* not her sheet's scrolling list: this card grows with its lines */
  .vl.list ol { margin: 4px 0 0; padding-left: 1.7em; } .vl.list li { margin: 3px 0; padding-left: 2px; }
  .vl.list li .at { display: block; font-size: .78em; opacity: .6; } .vl.list .none { opacity: .6; font-size: .9em; }
  .vl.stations { display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 6px; margin-top: 8px; }
  .vl.stations .st { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-width: 0; padding: 7px 9px; border: 0;
    border-radius: 10px; background: rgba(20,16,14,.62); color: #f3eee8; font: inherit; font-size: .86em; text-align: left; cursor: pointer;
    border: 1px solid rgba(233,221,211,.12); }
  .vl.stations .st:hover { background: rgba(20,16,14,.78); }
  .vl.stations .st.on { background: rgba(217,119,87,.85); border-color: transparent; }
  .vl.stations .st.asked { opacity: .6; }
  .vl.stations .n { font-weight: 600; width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vl.stations .g { font-size: .82em; opacity: .75; }
  .vl.routines ul { list-style: none; margin: 2px 0 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .vl.routines li { display: flex; align-items: center; gap: 10px; padding: 5px 10px; border-radius: 10px; background: rgba(20,16,14,.55); }
  .vl.routines li.off .txt { opacity: .5; }
  .vl.routines .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .vl.routines .n { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vl.routines .w { font-size: .84em; opacity: .8; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vl.routines .w.err { color: #f0a03c; opacity: 1; white-space: normal; }
  .vl.routines button { border: 1px solid rgba(233,221,211,.25); border-radius: 999px; background: rgba(20,16,14,.6); color: #f3eee8;
    font: inherit; font-size: .82em; padding: 3px 10px; cursor: pointer; white-space: nowrap; }
  .vl.routines button.sw-on { background: rgba(217,119,87,.85); border-color: transparent; }
  .vl.routines button.rm.sure { background: #b3402a; border-color: transparent; }
  .vl.routines button:disabled { opacity: .5; }
  .vl.timers ul { list-style: none; margin: 2px 0 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .vl.coming ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
  .vl.coming li { display: flex; align-items: baseline; gap: 10px; padding: 4px 10px; border-radius: 10px; background: rgba(20,16,14,.55); }
  .vl.coming .what { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vl.coming .left { flex: none; opacity: .8; font-variant-numeric: tabular-nums; }
  .vl.coming .glyph { flex: none; opacity: .7; }
  .vl.timers li { display: flex; align-items: baseline; gap: 10px; padding: 4px 10px; border-radius: 10px; background: rgba(20,16,14,.55); }
  .vl.timers .what { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .vl.timers .left { font-variant-numeric: tabular-nums; font-weight: 600; color: #f0a03c; white-space: nowrap; }
  .swatches { position: relative; display: flex; flex-wrap: wrap; gap: 10px; margin-top: 12px; }
  .swatches:empty { display: none; }
  .sw { width: 34px; height: 34px; border-radius: 50%; border: 2px solid rgba(255,255,255,.6); cursor: pointer; padding: 0;
        box-shadow: 0 1px 6px rgba(0,0,0,.5); }
  .sw:active { transform: scale(.92); }
  /* bare: inside another card's frame, which has the scene and the title */
  ha-card.bare { background: transparent; padding: 0; min-height: 0; overflow: visible; }
  ha-card.bare .bg, ha-card.bare .icon, ha-card.bare .title, ha-card.bare .fold { display: none; }
  ha-card.bare .head .sub { font-size: 1.05em; font-weight: 600; opacity: 1; }
  ha-card.compact { padding: 4px 6px; }
  ha-card.compact .head { position: absolute; top: 6px; right: 8px; z-index: 2; }
  ha-card.compact .head > :not(.icon) { display: none; } /* the corner: its icon alone (an empty title took a gap: 2026-12-09) */
  ha-card.compact .icon { width: 26px; height: 26px; --mdc-icon-size: 16px; }
  ha-card.compact .inner { margin-top: 0; margin-right: 34px; } /* clear of the corner's icon (26 px, 8 from the edge) */
  ha-card.compact .caption { position: absolute; left: 10px; right: 40px; bottom: 8px; margin: 0; z-index: 2; }
  /* a small card blooming: its lines step back while her words are on it (the tablet, 2026-12-03: they ran over each other) */
  ha-card.compact .inner { transition: opacity .4s ease; } ha-card.compact.bloom .inner { opacity: 0; }
`; }
  setConfig(c) {
    if (!c.scene) throw new Error("nina-domain-card: a scene is needed");
    this.c = Object.assign({ frame: 1, show_seconds: 10 }, c);
    if (this.root) return;
    const el = this.frame(null, 0, this.c.icon || "mdi:home", "", ""); // its scene's frames: its own (SCENES, below)
    this.root.querySelector(".icon").insertAdjacentHTML("beforeend", `<span class="badge"></span>`);
    this.root.querySelector(".head").insertAdjacentHTML("beforeend", `<button class="fold" type="button"></button>`);
    if (!this.c.compact) headButtons(this.root.querySelector(".head"), this.c.buttons); // its facilities (a compact card's head is its icon: they are on it opened large)
    const hb = this.root.querySelector(".head .hbs:last-child"); // before its fold
    if (hb) hb.after(this.root.querySelector(".head .fold"));
    el.innerHTML = `<div class="caption"></div><div class="swatches"></div><div class="inner"></div>`;
    const card = this.root.querySelector("ha-card");
    if (this.c.height) card.style.minHeight = this.c.height;
    if (this.c.compact) card.classList.add("compact");
    if (this.c.bare) card.classList.add("bare");
    if (parseInt(this.c.height) >= 400) card.classList.add("tall");
    if (!this.c.expanded && !this.c.bare) { // a single click on its icon or title: the card large (expand: a fuller card for it)
      this.root.querySelector(".title").addEventListener("click", (e) => { e.stopPropagation(); this.open(); }); // its icon's: Base's
      card.classList.add("expandable");
    }
    if (this.c.inside && !window.loadCardHelpers) { // one of her cards inside this frame
      const [tag, conf] = this.c.inside, el = document.createElement(tag);
      try { el.setConfig?.(conf || {}); } catch (e) { el.textContent = `${tag}: ${e.message}`; }
      this.insideEl = el; this.root.querySelector(".inner").appendChild(el);
    }
    if (this.c.collapsible && !this.c.expanded) { // the fold: the card to its head and controls, and back
      card.classList.add("collapsible");
      this.folded = localStorage.getItem(`nina-fold-${this.c.scene}`) === "1";
      this.root.querySelector(".fold").addEventListener("click", (e) => {
        e.stopPropagation(); this.folded = !this.folded;
        localStorage.setItem(`nina-fold-${this.c.scene}`, this.folded ? "1" : "0"); this.showView();
      });
    }
    this.root.querySelector(".title").textContent = this.c.title || "";
    this.root.querySelector(".sub").textContent = this.c.subtitle || "";
    for (const s of this.c.swatches || []) {
      const b = document.createElement("button");
      b.className = "sw"; b.title = s.name; b.style.background = s.color;
      b.addEventListener("click", () => this.say(s.say || `make the bedroom light ${s.name}`));
      this.root.querySelector(".swatches").appendChild(b);
    }
    SCENES.then((sc) => {
      this.scenes = sc;
      const n = sc.frames[this.c.scene] || 1;
      const bg = this.root.querySelector(".bg");
      for (let i = 1; i <= n; i++) {
        const im = sceneImg(`${ASSETS}scenes/${this.c.scene}/${i}`, bg.getBoundingClientRect().width); im.loading = "lazy";
        if (this.c.focus) im.style.objectPosition = this.c.focus; // the crop's centre: on a small card, the scene's object, not her face
        bg.appendChild(im);
      }
      this.play(); // as in the review: the first frame, a pause, the next
      this.tools = this.c.tools || Object.entries(sc.tools).filter(([, s]) => s === this.c.scene).map(([t]) => t);
    });
    if (this.c.card && window.loadCardHelpers) this.inner(this.c.card);
    bus.start();
    this.showView();
  }
  open() { // a fuller card for it, large
    const conf = { ...this.c, compact: false, controls_only: false, expanded: true, focus: undefined, height: "min(78vh, 560px)", card: this.c.expand || this.c.card };
    delete conf.expand;
    if (this.c.expand_inside && !window.loadCardHelpers) { // her card inside the large one, instead of the lines
      conf.inside = this.c.expand_inside; delete conf.expand_inside; delete conf.view; delete conf.empty;
    }
    expand("nina-domain-card", conf);
  }
  async inner(conf) {
    const helpers = await window.loadCardHelpers?.();
    if (!helpers) return;
    this.child = helpers.createCardElement(conf);
    if (this._hass) this.child.hass = this._hass;
    this.root.querySelector(".inner").appendChild(this.child);
  }
  set hass(h) {
    this._hass = h;
    if (this.child) this.child.hass = h;
    for (const id of this.c.entities || []) { // a watched entity changed: the card blooms with its new state
      const st = h.states[id];
      if (!st) continue;
      this.seen ||= {};
      const key = st.state + JSON.stringify(st.attributes?.hs_color || st.attributes?.color_temp_kelvin || st.attributes?.brightness || "");
      if (this.seen[id] !== undefined && this.seen[id] !== key) {
        const name = st.attributes?.friendly_name || id;
        this.cue({ name: "@entity", result: { text: `${name}: ${st.state === "on" ? "on" : st.state}` } }, true);
      }
      this.seen[id] = key;
    }
  }
  // showView: her context lines whose keys match config view (her own screens: no Home Assistant card inside)
  showView() {
    if ((!this.c.view && !this.c.empty) || this.child || this.insideEl || window.loadCardHelpers) return; // inside Home Assistant: its own card; one of hers inside
    const re = this.c.view ? new RegExp(this.c.view) : null, box = this.root.querySelector(".inner");
    // her stations (music.stations) on any card of the music's scene, whatever its view (the Home Assistant plugin's
    // Radio card names only the players): her Radio card's tiles (the user, 2026-12-03)
    let ls = re ? (bus.view || []).filter((l) => re.test(l.key) || (this.c.scene === "music" && l.key === "music.stations")) : [];
    if (!ls.length && this.c.view_else) ls = (bus.view || []).filter((l) => new RegExp(this.c.view_else).test(l.key)); // a host older than its view
    // her stations only on the card opened large (the Music page, a tap), under its controls: on Home the card is the
    // control (the user, 2026-12-03: focus on control; there may be no station, or many)
    const ctl = !!this.c.controls_only; // only its controls, what plays in its subtitle (the Radio on Home)
    // her own radio's line (music.now: what plays, its warning): Home Assistant's player line is not shown beside it (the
    // user, 2026-12-06: "Music Player Daemon: off" while her radio played by itself, or not at all)
    const radio = this.c.scene === "music" ? (bus.view || []).find((l) => l.key === "music.now") : null;
    this.radio = radio?.items?.[0] || null;
    const lines = ctl ? [] : ls.filter((l) => l.key !== "music.stations" && l.key !== "music.now" && !(radio && /^media_player\./.test(l.key))),
      st = ctl || this.c.compact || this.folded ? [] : ls.filter((l) => l.key === "music.stations" && l.items?.length);
    const fold = this.root.querySelector(".fold"); // its glyph: a bar folds it, a square opens it
    fold.innerHTML = this.folded ? '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2"><rect x="5" y="5" width="14" height="14" rx="2"/></svg>'
      : '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 17h12"/></svg>';
    fold.title = this.folded ? "Open" : "Fold"; fold.setAttribute("aria-label", fold.title);
    if (this.c.scene === "music" && !this.c.compact) { // what plays, in its subtitle (her radio's line), else as configured
      const r = this.radio, on = ls.find((l) => l.key === "music.stations")?.items?.find((it) => it.playing);
      const name = r?.station || on?.text;
      this.root.querySelector(".sub").textContent = !name || r?.state === "off" ? (this.c.subtitle || "")
        : r?.state === "opening" ? `… ${name}` : r?.state === "paused" ? `⏸ ${name}` : `▶ ${name}${r?.muted ? " · muted" : ""}`;
    }
    const fi = this.findEl?.querySelector("input"), typing = fi && (this.root.activeElement === fi || document.activeElement === fi);
    const caret = typing ? [fi.selectionStart, fi.selectionEnd] : null; // the search box keeps its focus across this redraw
    box.replaceChildren(...lines.slice(0, this.c.compact || this.folded ? 2 : 12).map((l) => {
      if (l.key === "coming.nina" && Array.isArray(l.items)) return this.comingOf(l); // her Agenda: what's coming, by time
      if (/^timer\./.test(l.key) && Array.isArray(l.items)) return this.timersOf(l); // her timers: a list, each counting down
      if (/^routines\./.test(l.key) && Array.isArray(l.items)) return this.routinesOf(l); // her routines: a list, each with its switch
      if (l.key === "music.stations" && Array.isArray(l.items)) return this.stationsOf(l); // her stations: tiles, a tap plays one
      if (Array.isArray(l.items) && !this.c.compact) return this.listOf(l); // a list: numbered, from the top, each with its time
      const d = document.createElement("div"), i = l.text.indexOf(":");
      d.className = "vl";
      if (i > 0 && i < 40) { const b = document.createElement("b"); b.textContent = l.text.slice(0, i); d.append(b, l.text.slice(i)); }
      else d.textContent = l.text;
      return d;
    }));
    if (this.c.scene === "timers") { // the count in its subtitle; none: as configured
      const n = ls.filter((l) => /^timer\./.test(l.key)).reduce((a, l) => a + (l.items?.length || 0), 0);
      this.root.querySelector(".sub").textContent = n ? `${n} set` : (this.c.subtitle || "");
    }
    if (this.c.scene === "routines") { // how many are on, in its subtitle; none: as configured
      const its = ls.filter((l) => /^routines\./.test(l.key)).flatMap((l) => l.items || []);
      this.root.querySelector(".sub").textContent = its.length ? `${its.filter((it) => it.on).length} on of ${its.length}` : (this.c.subtitle || "");
    }
    if (!ls.length && this.c.empty && !this.folded && !ctl) { const d = document.createElement("div"); d.className = "vl"; d.textContent = this.c.empty.replace("{who}", who()); box.replaceChildren(d); } // {who}: whoever is here
    if (this.c.scene === "music") { // the radio's buttons, as in a car; its warning; a station by its name
      box.append(this.musicButtons());
      const w = this.radio?.warn;
      if (w && Date.now() - Date.parse(w.at) < 10 * 60 * 1000) { // one short line (the user, 2026-12-06: the long one was unreadable)
        const d = document.createElement("div"); d.className = "rwarn";
        d.textContent = radioWarning(w);
        d.title = `${w.station}: ${w.why}`; // the whole of it, on hover
        box.append(d);
      }
      if (!ctl && !this.c.compact && !this.folded) box.append(this.findBox());
    }
    const q = this.radio?.query, found = this.radio?.found || [];
    if (q && found.length && !ctl && !this.c.compact && !this.folded) box.append(this.resultsOf(q, found)); // a search: its stations, for now
    else for (const l of st) box.append(this.stationsOf(l)); // else her stations (favourites first, then her top ones)
    if (typing && fi.isConnected) { fi.focus(); try { fi.setSelectionRange(...caret); } catch { /* a search input without a caret */ } }
  }
  // stationsOf: her stations (her panel's music.stations: the four played last, then by the taste's belief now) as small
  // tiles in a grid: its name, its genre, played lately or liked, the one playing lit; a tap plays it (music_play: her
  // music rules, as if its name were said). Compact (Home): the first six.
  stationsOf(l) {
    const grid = document.createElement("div"); grid.className = "vl stations";
    for (const it of l.items.slice(0, 12)) {
      const b = document.createElement("div"); b.className = "st" + (it.playing ? " on" : ""); b.tabIndex = 0; b.setAttribute("role", "button");
      const mark = it.playing ? "▶ playing" : it.recent ? "lately" : it.p >= 0.6 ? "♥ liked" : it.p && it.p < 0.4 ? "skipped" : "";
      b.innerHTML = `<span class="n"></span><span class="g"></span><button type="button" class="fav"></button>`;
      const fv = b.querySelector(".fav"); // ⭐ on the tile: a favourite kept for good, first in the list (the user, 2026-12-06)
      fv.textContent = it.fav ? "★" : "☆"; fv.classList.toggle("on", !!it.fav);
      fv.title = it.fav ? `Take ${it.text} out of your favourites` : `Keep ${it.text} as a favourite`; fv.setAttribute("aria-label", fv.title);
      fv.addEventListener("click", (ev) => {
        ev.stopPropagation(); it.fav = !it.fav; fv.textContent = it.fav ? "★" : "☆"; fv.classList.toggle("on", it.fav);
        this.post("music_fav", `${it.fav ? "on" : "off"} ${it.text}`);
      });
      b.querySelector(".n").textContent = it.text;
      b.querySelector(".g").textContent = [it.genre && it.genre !== "gx" ? it.genre : "", mark].filter(Boolean).join(" · ");
      b.title = `Play ${it.text}`;
      const play = (ev) => { // a tap plays that very station (music_play: as if its name were said: hers, not swapped)
        ev.stopPropagation(); if (b.classList.contains("asked")) return; b.classList.add("asked");
        this.post("music_play", it.text).then((r) => { if (r?.error) b.title = r.error; }).finally(() => setTimeout(() => b.classList.remove("asked"), 1500));
      };
      b.addEventListener("click", play);
      b.addEventListener("keydown", (ev) => { if (ev.key === "Enter" || ev.key === " ") play(ev); });
      grid.append(b);
    }
    return grid;
  }
  // timersOf: her timers (her panel's timer.nina line, nina-live timers.Host.Items) as a list, each with its time left (a
  // countdown, ticking each second), when it comes back, or what it waits for (the user, 2026-12-02: two or three timers,
  // a list, not a line)
  timersOf(l) {
    const wrap = document.createElement("div"); wrap.className = "vl timers";
    const ol = document.createElement("ul");
    const left = (ms) => { const s = Math.max(0, Math.round(ms / 1000)); return s >= 3600 ? `${Math.floor(s / 3600)} h ${String(Math.floor(s / 60) % 60).padStart(2, "0")}` : `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`; };
    const rows = [];
    const when = (it) => { const t = it.at ? Date.parse(it.at) : NaN; return isNaN(t) || t < 946684800000 ? Infinity : t; };
    for (const it of [...l.items].sort((a, b) => when(a) - when(b))) { // the next to ring first
      const li = document.createElement("li"), t = document.createElement("span"), m = document.createElement("span");
      t.className = "what"; t.textContent = it.text; m.className = "left";
      const at = it.at ? new Date(it.at) : null, ok = at && !isNaN(at) && at.getFullYear() > 2000;
      rows.push(() => { m.textContent = it.when ? (ok ? `${it.when} · next ${at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}` : it.when) : ok ? left(at - Date.now()) : ""; });
      li.append(t, m); ol.append(li);
    }
    const tick = () => rows.forEach((f) => f());
    tick(); clearInterval(this.tTimers); this.tTimers = setInterval(() => (wrap.isConnected ? tick() : clearInterval(this.tTimers)), 1000);
    wrap.append(ol); return wrap;
  }
  // routinesOf: her routines (the user, 2026-12-06: all of them on the home screen, to turn off or remove the ones the
  // person does not like). Each: its name, when it starts and what it does, a switch (on/off: at once), and ✕ to remove
  // it for good (a second tap within three seconds: nothing is removed by one slip; never hers). Her panel's routine
  // action is the person's own hand; what her rules answered when they refused is shown in the row.
  // comingOf: her Agenda's what's coming (comingRow each), the running timers counting down each second; nothing
  // coming: its empty line, in her words
  comingOf(l) {
    const wrap = document.createElement("div"); wrap.className = "vl coming";
    if (!l.items.length) { wrap.textContent = (this.c.empty || "Nothing coming.").replace("{who}", who()); return wrap; }
    const ul = document.createElement("ul"), rows = [];
    for (const it of l.items.slice(0, this.c.compact || this.folded ? 3 : 12)) {
      const li = document.createElement("li"), g = document.createElement("span"), t = document.createElement("span"), m = document.createElement("span");
      g.className = "glyph"; t.className = "what"; m.className = "left";
      const r = comingRow(it); g.textContent = r.glyph; t.textContent = r.text;
      rows.push(() => { m.textContent = comingRow(it).when; });
      li.className = it.kind || ""; li.append(g, t, m); ul.append(li);
    }
    const tick = () => rows.forEach((f) => f());
    tick(); clearInterval(this.tComing);
    if (l.items.some((it) => it.live)) this.tComing = setInterval(() => (wrap.isConnected ? tick() : clearInterval(this.tComing)), 1000);
    wrap.append(ul); return wrap;
  }
  routinesOf(l) {
    const wrap = document.createElement("div"); wrap.className = "vl routines";
    const ul = document.createElement("ul");
    for (const it of l.items) {
      const r = routineRow(it), li = document.createElement("li"); li.className = it.on ? "" : "off";
      const txt = document.createElement("div"), n = document.createElement("span"), w = document.createElement("span");
      txt.className = "txt"; n.className = "n"; w.className = "w";
      n.textContent = r.name; w.textContent = [r.what, r.last].filter(Boolean).join(" · "); w.title = w.textContent;
      txt.append(n, w); li.append(txt);
      const ask = (b, arg) => { // the answer comes back as her panel's view event (the list again); a refusal stays in the row
        b.disabled = true;
        this.post("routine", arg).then((x) => { if (x?.error) { w.textContent = x.error; w.classList.add("err"); } }).finally(() => { b.disabled = false; });
      };
      const sw = document.createElement("button"); sw.type = "button"; sw.className = it.on ? "sw-on" : "";
      sw.textContent = it.on ? "on" : "off"; sw.title = it.on ? `Turn ${it.name} off` : `Turn ${it.name} on`; sw.setAttribute("aria-label", sw.title);
      sw.setAttribute("aria-pressed", String(!!it.on));
      sw.addEventListener("click", (ev) => { ev.stopPropagation(); ask(sw, r.toggle); });
      li.append(sw);
      if (r.remove) {
        const rm = document.createElement("button"); rm.type = "button"; rm.className = "rm"; rm.textContent = "✕";
        rm.title = `Remove ${it.name}`; rm.setAttribute("aria-label", rm.title);
        // the first tap asks; the question is the card's (this.rmSure), so the list drawn again meanwhile (her view
        // event) keeps it; it forgets the question by itself after three seconds
        const sure = () => this.rmSure?.id === it.id && this.rmSure.until > Date.now();
        const show = () => { rm.classList.toggle("sure", sure()); rm.textContent = sure() ? "remove?" : "✕"; };
        show();
        rm.addEventListener("click", (ev) => {
          ev.stopPropagation();
          if (!sure()) {
            this.rmSure = { id: it.id, until: Date.now() + 3000 }; show();
            setTimeout(() => { if (rm.isConnected) show(); else this.showView?.(); }, 3050);
            return;
          }
          this.rmSure = null; ask(rm, r.remove);
        });
        li.append(rm);
      }
      ul.append(li);
    }
    wrap.append(ul); return wrap;
  }
  // listOf: a to-do list line with its items: its name, then its items numbered in the list's order, each with when it
  // was put there (the time alone today, else the day) and its due day
  listOf(l) {
    const wrap = document.createElement("div"); wrap.className = "vl list";
    const h = document.createElement("b"); h.textContent = l.text.slice(0, Math.max(0, l.text.indexOf(":"))) || "List"; wrap.append(h);
    if (!l.items.length) { const e = document.createElement("div"); e.className = "none"; e.textContent = "nothing on it"; wrap.append(e); return wrap; }
    const ol = document.createElement("ol");
    const when = (iso) => {
      const d = new Date(iso); if (!iso || isNaN(d) || d.getFullYear() < 2000) return "";
      return new Date().toDateString() === d.toDateString() ? d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })
        : d.toLocaleDateString([], { day: "numeric", month: "short" }) + " " + d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    };
    for (const it of l.items) {
      const li = document.createElement("li"), t = document.createElement("span"), m = document.createElement("span");
      t.textContent = it.text; m.className = "at";
      m.textContent = [when(it.at), it.due ? "due " + new Date(it.due + "T12:00").toLocaleDateString([], { day: "numeric", month: "short" }) : ""].filter(Boolean).join(" · ");
      li.append(t, m); ol.append(li);
    }
    wrap.append(ol); return wrap;
  }
  // post: her panel's action, its answer ({error} on failure).
  post(action, arg) {
    return port(bus.panel).act(action, arg).catch((e) => ({ error: String(e) }));
  }
  // musicButtons: the radio as in a car (the user, 2026-12-06): ⏮ the station before, ▶/⏸ one button (her music rules'
  // verbs: the usual again, stop), ⏭ another station, ⭐ the one playing kept as a favourite, 🔇 mute, then quieter and
  // louder. ⏮ ⏭ ⭐ 🔇 are her panel's music action straight to the radio (no voice); compact (Home): ⏮ ▶/⏸ ⏭.
  musicButtons() {
    const svg = (p) => `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${p}</svg>`;
    const r = this.radio || {}, on = r.state === "playing" || r.state === "opening";
    const all = [
      ["prev", "The station before", svg('<path d="M6 5v14M19 5l-10 7 10 7z" fill="currentColor"/>'), !r.prev],
      [on ? "stop" : "again", on ? "Pause" : "Play", on ? svg('<rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor"/><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor"/>')
        : svg('<path d="M7 5l12 7-12 7z" fill="currentColor"/>'), false, "play"],
      ["next", "Another station", svg('<path d="M18 5v14M5 5l10 7-10 7z" fill="currentColor"/>'), false],
      ["fav", r.fav ? "A favourite: take it out" : "Keep this station as a favourite", svg('<path d="M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9z"' + (r.fav ? ' fill="currentColor"' : "") + "/>"), !r.station, r.fav ? "on" : ""],
      [r.muted ? "unmute" : "mute", r.muted ? "Sound on" : "Mute", r.muted ? svg('<path d="M4 9v6h4l5 4V5L8 9z" fill="currentColor"/><path d="M17 9l4 6M21 9l-4 6"/>')
        : svg('<path d="M4 9v6h4l5 4V5L8 9z" fill="currentColor"/><path d="M17 8.5a5 5 0 0 1 0 7"/>'), !r.station, r.muted ? "on" : ""],
      ["quieter", "Quieter", svg('<path d="M6 12h12"/>'), false],
      ["louder", "Louder", svg('<path d="M6 12h12M12 6v12"/>'), false]];
    const row = document.createElement("div"); row.className = "mbtns";
    const shown = this.c.compact ? all.filter(([v]) => ["prev", "again", "stop", "next"].includes(v)) : all;
    for (const [verb, label, icon, off, cls] of shown) {
      const b = document.createElement("button"); b.type = "button"; b.title = label; b.setAttribute("aria-label", label); b.innerHTML = icon;
      if (cls) b.className = cls;
      b.disabled = !!off;
      b.addEventListener("click", (ev) => {
        ev.stopPropagation(); b.disabled = true;
        const done = verb === "fav" ? this.post("music_fav", `${r.fav ? "off" : "on"} `) : this.post("music", verb);
        done.then((x) => { if (x?.error) b.title = `${label}: ${x.error}`; }).finally(() => (b.disabled = false));
      });
      row.append(b);
    }
    return row;
  }
  // findBox: a station by its name, typed (the user, 2026-12-06): her station search (music_search): one found plays,
  // several are listed in place of her stations until the search is cleared (the box emptied, or ✕).
  findBox() {
    if (this.findEl) { // the same box across her view's updates (every few seconds): what is typed, and the caret, stay
      const i = this.findEl.querySelector("input");
      if (document.activeElement !== i && this.root?.activeElement !== i) i.value = this.radio?.query || this.typed || "";
      return this.findEl;
    }
    const f = document.createElement("form"); f.className = "rfind"; this.findEl = f;
    f.innerHTML = `<input type="search" placeholder="Find a station by its name…" enterkeyhint="search" aria-label="Find a station by its name"><button type="submit">Find</button>`;
    const i = f.querySelector("input"), b = f.querySelector("button");
    i.value = this.radio?.query || this.typed || "";
    f.addEventListener("click", (ev) => ev.stopPropagation());
    i.addEventListener("input", () => { this.typed = i.value; if (!i.value.trim() && this.radio?.query) this.post("music_search", ""); });
    f.addEventListener("submit", (ev) => {
      ev.preventDefault(); ev.stopPropagation();
      const name = i.value.trim(); if (!name) { this.post("music_search", ""); return; }
      b.disabled = true; b.textContent = "Looking…";
      this.post("music_search", name).then((x) => { b.title = x?.error ? x.error.replace(/^music: /, "") : ""; if (x?.error) b.textContent = "None"; })
        .finally(() => setTimeout(() => { b.disabled = false; b.textContent = "Find"; }, 1200));
    });
    return f;
  }
  // resultsOf: the search's stations as tiles (a tap plays that very stream: music_play_id), under "Found for …" and its ✕.
  resultsOf(q, found) {
    const wrap = document.createElement("div");
    const head = document.createElement("div"); head.className = "vl rhead";
    head.innerHTML = `<b></b><button type="button" class="rclear" title="Clear the search" aria-label="Clear the search">✕</button>`;
    head.querySelector("b").textContent = `Found for “${q}”`;
    head.querySelector(".rclear").addEventListener("click", (ev) => { ev.stopPropagation(); this.typed = ""; this.post("music_search", ""); });
    const grid = document.createElement("div"); grid.className = "vl stations";
    for (const it of found) {
      const t = document.createElement("div"); t.className = "st" + (it.playing ? " on" : ""); t.tabIndex = 0; t.setAttribute("role", "button");
      t.innerHTML = `<span class="n"></span><span class="g"></span><button type="button" class="fav"></button>`;
      t.querySelector(".n").textContent = it.text;
      t.querySelector(".g").textContent = [it.genre, it.playing ? "▶ playing" : ""].filter(Boolean).join(" · ");
      t.title = `Play ${it.text}`;
      const fv = t.querySelector(".fav"); fv.textContent = it.fav ? "★" : "☆"; fv.classList.toggle("on", !!it.fav);
      fv.title = it.fav ? `Take ${it.text} out of your favourites` : `Keep ${it.text} as a favourite`;
      fv.addEventListener("click", (ev) => { ev.stopPropagation(); it.fav = !it.fav; fv.textContent = it.fav ? "★" : "☆"; fv.classList.toggle("on", it.fav); this.post("music_fav", `${it.fav ? "on" : "off"} ${it.text}`); });
      const play = (ev) => { ev.stopPropagation(); if (t.classList.contains("asked")) return; t.classList.add("asked");
        this.post("music_play_id", it.id).then((x) => { if (x?.error) t.title = x.error; }).finally(() => setTimeout(() => t.classList.remove("asked"), 1500)); };
      t.addEventListener("click", play);
      t.addEventListener("keydown", (ev) => { if (ev.key === "Enter" || ev.key === " ") play(ev); });
      grid.append(t);
    }
    wrap.append(head, grid);
    return wrap;
  }
  connectedCallback() { bus.cards.add(this); this.showView?.(); }
  disconnectedCallback() { bus.cards.delete(this); }
  getCardSize() { return 2; }
  say(text) {
    port(bus.panel).act("type", text).catch(() => {});
  }
  // play: the scene's frames in turn (the first, a pause, the next…), held on the last
  play() {
    const imgs = [...this.root.querySelectorAll(".bg img")];
    (this.tSteps || []).forEach(clearTimeout);
    const step = (this.c.frame_seconds || 4) * 1000;
    imgs.forEach((x, i) => x.classList.toggle("nina-shown", i === 0));
    this.tSteps = imgs.slice(1).map((im, i) => setTimeout(() => imgs.forEach((x) => x.classList.toggle("nina-shown", x === im)), (i + 1) * step));
  }
  // cue: one of her tools: bloom (the scene replayed, her words), then collapse into the icon
  cue(e, entity) {
    if (!entity && !this.tools?.includes(e.name)) return;
    const card = this.root.querySelector("ha-card");
    const text = e.result?.text || "";
    this.root.querySelector(".caption").textContent = text;
    clearTimeout(this.tEnd);
    card.classList.add("bloom");
    this.play();
    const n = this.root.querySelectorAll(".bg img").length;
    this.tEnd = setTimeout(() => { card.classList.remove("bloom"); if (e.args?.intent !== "QUERY") this.mark(e, text); }, // a query says nothing of its own (its list is hers): the card keeps what is set
      Math.max(this.c.show_seconds * 1000, n * (this.c.frame_seconds || 4) * 1000 + 1500));
  }
  // mark: what the collapse leaves on the icon; a timer counts down to its end
  mark(e, text) {
    const icon = this.root.querySelector(".icon"), badge = this.root.querySelector(".badge");
    clearInterval(this.tCount); clearTimeout(this.tMark);
    this.root.querySelector(".sub").textContent = text.length > 60 ? text.slice(0, 57) + "…" : text;
    let mins = +e.args?.minutes || 0;
    const intent = e.args?.intent || "SET";
    if (intent === "ALARM" && /^\d{1,2}:\d{2}$/.test(e.args?.at || "")) { // an alarm: the countdown to its clock time (today, else tomorrow)
      const [h, m] = e.args.at.split(":").map(Number), t = new Date();
      t.setHours(h, m, 0, 0);
      if (t <= new Date()) t.setDate(t.getDate() + 1);
      mins = (t - Date.now()) / 60000;
    }
    if (this.c.countdown && mins > 0 && (intent === "SET" || intent === "ALARM")) {
      const end = Date.now() + mins * 60000;
      icon.classList.add("mark");
      const tick = () => {
        const s = Math.max(0, Math.round((end - Date.now()) / 1000));
        badge.textContent = s >= 3600 ? `${Math.floor(s / 3600)}h${String(Math.floor(s / 60) % 60).padStart(2, "0")}` : `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
        if (!s) { clearInterval(this.tCount); badge.textContent = ""; icon.classList.remove("mark"); }
      };
      tick(); this.tCount = setInterval(tick, 1000);
      return;
    }
    icon.classList.add("mark");
    this.tMark = setTimeout(() => icon.classList.remove("mark"), 10 * 60 * 1000); // a recent act: marked ten minutes
  }
}
customElements.define("nina-domain-card", NinaDomainCard);
window.customCards = window.customCards || [];
window.customCards.push({ type: "nina-domain-card", name: "Nina's domain", description: "A card in Nina's look: its scene behind it, blooming when she uses the domain." });
