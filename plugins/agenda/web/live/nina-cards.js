// Nina's cards for Home Assistant (acasa ha-ui, 2026-11-25; the user: a Nina card in Home Assistant's
// full mode, her settings and her activities, and a card of their own for the surprises, in either
// mode). All talk to her panel (:8770; CORS for Home Assistant's origin) and wear her card scheme:
// a Codex scene as the background, the controls on it.
//
//   type: custom:nina-settings-card     her look (automatic or pinned), the temperament's tuning; her voice is each persona's (nina-persona-card) (her name is fixed: her wake word is trained on it)
//   type: custom:nina-activity-card     what she did lately: her tools, her moods, who came by, surprises
//   type: custom:nina-surprises-card    the loop workspace's surprises: open, taken, ruled (panel /metis/)
//   type: custom:nina-photos-card       a Google Photos album as a slideshow (album: its name; Home Assistant's
//                                       Google Photos integration: the albums she made and filled)
//   type: custom:nina-video-card        a YouTube playlist (playlist: its id) or video (video: its id), embedded
//   type: custom:nina-setup-card        her guided setup: her keys, her Google account, her channels, one at a time
//   type: custom:nina-bubble-card       her sound bubble: the one sound knob (her voice and the music), as a space
//                                       in the room; the distance calibration's points (room: 5, metres wide)
import { hushKeeper, youTube, mediaElements } from "./nina-hush.js";
import * as ui from "./nina-ui.js";
import { who, follow } from "./nina-who.js"; // whoever is here, by name (not "Nina" when Elio is)
const { mount } = ui;
const ASSETS = new URL(".", import.meta.url).pathname;
import { port, panelOf } from "./nina-port.js"; // how her screens reach her panel: the only transport
const PANEL = panelOf();
// every answer read as text, then JSON; an error comes as {error} (a plain-text one was "Unexpected token…
// is not valid JSON" on the bubble card, 2026-11-26)
// her panel, through the port (nina-port.js: the only transport): P.act (an action of the person's), P.state, …;
// api, by path: window.Nina.api, for plugins' cards
const P = port(PANEL), api = P.call;

// her card scheme: nina-ui.js (her page's sheet, adopted by every card; its catalog of elements)

// a card in her scheme: nina-ui.js Base (her frame, its scene, its head; the icon opens it large)
const NinaBase = ui.Base;

// ---- settings ---------------------------------------------------------------------------------
class NinaSettingsCard extends NinaBase {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("explain", 2, "mdi:account-cog", "Nina", "her look and her temperament");
    el.innerHTML = `
      <div class="row"><label>Her look</label><select class="persona"><option value="auto">automatic (her temperament)</option></select></div>
      <div class="row wake" style="display:none"><label>Wake word</label><label class="note" style="flex:1"><input type="checkbox" class="wakew"> she sleeps until she hears “Hey <span class="wkname">Nina</span>” (only then is she listening to the cloud)</label><button class="ghost wakerst" style="display:none">Restart her</button></div>
      <div class="row noisef" style="display:none"><label>Noise filter</label><label class="note" style="flex:1"><input type="checkbox" class="noisew"> taps, clicks and typing never reach her: only a voice does</label></div>
      <div class="row"><label>Do not disturb</label><label class="note" style="flex:1"><input type="checkbox" class="dndw"> she keeps plain things to herself; anything urgent is still told</label><span class="note dndnow"></span></div>
      <div class="dndspans"></div>
      <div class="row"><label></label><button class="ghost dndadd" title="A time of day when do-not-disturb turns on by itself, as on a phone">Add a time</button><span class="note dndmsg"></span></div>
      <div class="row"><label>Greeting</label><label class="note" style="flex:1"><input type="checkbox" class="greetw"> she greets whoever comes in after the place was empty, and may make a remark to somebody who stays; how far she goes is her mood's</label><span class="note greetmsg"></span></div>
      <div class="row"><label>Temperament</label><input type="range" class="w0" min="0" max="1" step="0.05"><span class="val v0"></span></div>
      <div class="row"><label>The hour</label><input type="range" class="w1" min="0" max="1" step="0.05"><span class="val v1"></span></div>
      <div class="row"><label>Activity</label><input type="range" class="w2" min="0" max="1" step="0.05"><span class="val v2"></span></div>
      <div class="row"><label>A mood holds</label><input type="range" class="ms" min="15" max="240" step="15"><span class="val vms"></span></div>
      <div class="row"><label>Mood swing</label><input type="range" class="adv" min="0" max="0.2" step="0.01"><span class="val vadv"></span></div>
      <div class="row"><button class="save">Save</button><button class="ghost reset" title="The five sliders back to her character's own tuning (her temperament file); her face and voice are kept">Defaults</button><span class="note msg"></span></div>
      <div class="note">The temperament, the hour and what the home is doing choose her mood; a mood holds a while, and a new one needs the swing's margin to win. Her name is fixed: her wake word is trained on it.</div>`;
    const q = (s) => this.root.querySelector(s);
    const show = () => { q(".v0").textContent = (+q(".w0").value).toFixed(2); q(".v1").textContent = (+q(".w1").value).toFixed(2);
      q(".v2").textContent = (+q(".w2").value).toFixed(2); q(".vms").textContent = q(".ms").value + "m"; q(".vadv").textContent = (+q(".adv").value).toFixed(2); };
    this.root.querySelectorAll("input[type=range]").forEach((r) => r.addEventListener("input", show));
    const load = () => P.state().then((s) => {
      const st = s.facts?.settings || {};
      const ps = q(".persona");
      ps.querySelectorAll("option:not([value=auto])").forEach((o) => o.remove());
      for (const p of st.personas || []) { const [art, mood] = p.split(":"); const o = document.createElement("option"); o.value = art; o.textContent = `${art} (${mood})`; ps.appendChild(o); }
      ps.value = st.persona && st.persona !== "" ? st.persona : "auto";
      // the wake word: offered where this device hears her name itself (choices.wake_word: this start's on/off)
      const wk = s.choices?.wake_word;
      q(".wake").style.display = wk ? "" : "none";
      { const wn = q(".wkname"); if (wn && !wn.dataset.follows) { wn.dataset.follows = "1"; follow(wn, (n) => { wn.textContent = n; }); } } // whoever is here
      if (wk) { q(".wakew").checked = !!s.prefs?.wake_word; q(".wakerst").style.display = !!s.prefs?.wake_word !== (wk[0] === "on") ? "" : "none"; }
      // the noise filter: offered where this device has its voice detector (choices.noise_filter), switched at once
      q(".noisef").style.display = s.choices?.noise_filter ? "" : "none";
      q(".noisew").checked = !!s.prefs?.noise_filter;
      takeDND(st.dnd);
      q(".greetw").checked = !!st.greet;
      const w = st.weights || [0.45, 0.45, 0.1];
      q(".w0").value = w[0]; q(".w1").value = w[1]; q(".w2").value = w[2];
      q(".ms").value = parseInt(st.min_stay) * (String(st.min_stay).includes("h") ? 60 : 1) + (String(st.min_stay).match(/h(\d+)m/) ? +String(st.min_stay).match(/h(\d+)m/)[1] : 0) || 90;
      q(".adv").value = st.advantage ?? 0.06;
      show();
    }).catch(() => { q(".msg").textContent = "her panel is not reachable"; });
    load();
    // do-not-disturb (nina-live core/dnd.go): the switch, and the times of day it turns on by itself (as a phone has
    // them: from, to, the days). Each change is saved at once (actions dnd, dnd_spans); the phone's own is shown.
    const DAYS = [[1, "M"], [2, "T"], [3, "W"], [4, "T"], [5, "F"], [6, "S"], [0, "S"]];
    const DAYNAMES = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
    let spans = [];
    const saveSpans = async () => {
      try { const r = await P.act("dnd_spans", JSON.stringify(spans)); if (r?.error) throw r.error; q(".dndmsg").textContent = "saved"; setTimeout(() => (q(".dndmsg").textContent = ""), 2000); }
      catch (e) { q(".dndmsg").textContent = "not saved: " + e; }
    };
    const drawSpans = () => {
      const box = q(".dndspans"); box.textContent = "";
      spans.forEach((sp, i) => {
        const row = document.createElement("div"); row.className = "row dndspan";
        row.innerHTML = `<label></label><input type="checkbox" class="on" title="in use"><input type="time" class="from"><span class="note">to</span><input type="time" class="to"><span class="days"></span><button class="ghost rm" title="Remove this time" aria-label="Remove this time">✕</button>`;
        const on = row.querySelector(".on"), from = row.querySelector(".from"), to = row.querySelector(".to");
        on.checked = !sp.off; from.value = sp.from; to.value = sp.to;
        on.addEventListener("change", () => { sp.off = !on.checked; saveSpans(); });
        const time = (el, k) => el.addEventListener("change", () => { if (!el.value || (k === "from" ? el.value === sp.to : el.value === sp.from)) { el.value = sp[k]; return; } sp[k] = el.value; saveSpans(); });
        time(from, "from"); time(to, "to");
        for (const [d, letter] of DAYS) {
          const b = document.createElement("button"); b.className = "day"; b.textContent = letter; b.title = DAYNAMES[d];
          const every = !sp.days || !sp.days.length;
          b.setAttribute("aria-pressed", every || sp.days.includes(d) ? "true" : "false");
          b.addEventListener("click", () => {
            let ds = sp.days && sp.days.length ? sp.days.slice() : [0, 1, 2, 3, 4, 5, 6];
            ds = ds.includes(d) ? ds.filter((x) => x !== d) : ds.concat(d);
            if (!ds.length) return; // a time on no day: switch it off instead
            sp.days = ds.length === 7 ? [] : ds.sort(); drawSpans(); saveSpans();
          });
          row.querySelector(".days").appendChild(b);
        }
        row.querySelector(".rm").addEventListener("click", () => { spans.splice(i, 1); drawSpans(); saveSpans(); });
        box.appendChild(row);
      });
    };
    const takeDND = (d) => {
      if (!d) return;
      q(".dndw").checked = !!d.on;
      q(".dndnow").textContent = !d.now ? "" : d.why === "phone" ? "on now: your phone's" : d.why?.startsWith("schedule") ? "on now: its time" : "on now";
      if (!q(".dndspans").contains(document.activeElement)) { spans = (d.spans || []).map((x) => Object.assign({}, x)); drawSpans(); }
    };
    q(".dndw").addEventListener("change", async () => {
      try { const r = await P.act("dnd", q(".dndw").checked ? "on" : "off"); if (r?.error) throw r.error; }
      catch (e) { q(".dndmsg").textContent = "not saved: " + e; }
    });
    q(".dndadd").addEventListener("click", () => { spans.push({ from: "22:00", to: "07:00" }); drawSpans(); saveSpans(); });
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "settings") { takeDND(e.dnd); q(".greetw").checked = !!e.greet; } });
    // her greeting: her own setting, off until turned on (nina-live core/greet.go: her mood decides how far she goes)
    q(".greetw").addEventListener("change", async () => {
      try { const r = await P.act("greet", q(".greetw").checked ? "on" : "off"); if (r?.error) throw r.error; q(".greetmsg").textContent = ""; }
      catch (e) { q(".greetmsg").textContent = "not saved: " + e; }
    });
    q(".wakew").addEventListener("change", async () => {
      try { const r = await P.prefs({ wake_word: q(".wakew").checked }); if (r?.error) throw r.error; q(".msg").textContent = "the wake word: at her next start"; }
      catch (e) { q(".msg").textContent = "not saved: " + e; }
      load();
    });
    q(".noisew").addEventListener("change", async () => {
      try { const r = await P.prefs({ noise_filter: q(".noisew").checked }); if (r?.error) throw r.error; q(".msg").textContent = "the noise filter: " + (q(".noisew").checked ? "on" : "off"); }
      catch (e) { q(".msg").textContent = "not saved: " + e; }
      load();
    });
    q(".wakerst").addEventListener("click", async () => { q(".msg").textContent = "restarting her…"; await P.act("plugin_restart", "").catch(() => {}); });
    q(".save").addEventListener("click", async () => {
      try {
        // her look: "look" (not "persona", which is who is here: that action took this one and refused it). Her voice
        // is each persona's own, on "Who is here today": this card's Save set it back to the one it had loaded
        // (the maintainer, 2026-12-06: Elio here, speaking with Nina's voice)
        const r = await P.act("look", q(".persona").value); if (r?.error) throw r.error;
        await P.act("temperament", JSON.stringify({ weights: [+q(".w0").value, +q(".w1").value, +q(".w2").value], min_stay: q(".ms").value + "m", advantage: +q(".adv").value }));
        q(".msg").textContent = "saved"; setTimeout(() => (q(".msg").textContent = ""), 3000);
      } catch (e) { q(".msg").textContent = "not saved: " + e; }
    });
    q(".reset").addEventListener("click", async () => {
      try { const r = await P.act("temperament", "{}"); if (r?.error) throw r.error; q(".msg").textContent = "back to her own tuning"; setTimeout(() => (q(".msg").textContent = ""), 3000); }
      catch (e) { q(".msg").textContent = "not reset: " + e; }
      setTimeout(load, 500);
    });
    // photos: Add photos is on her gallery now, after its controls (nina-card.js .sadd; the user, 2026-12-07)
  }
}

// ---- the sound bubble ---------------------------------------------------------------------------
// The one sound knob (the user, 2026-11-25: not a sound level, the sound bubble: a 5-metre room, you
// put the bubble and she operates in that space). Her voice and the music carry to its edge: 1 m is
// the acoustic calibration's minimum (as loud at the array as a person), each doubling `slope` dB
// more, up to the echo canceller's limit (+12 dB). The distance calibration: stand somewhere, set
// the bubble until she is comfortable there, Save: the slope is fitted to the points.
const MAX_GAIN = 12; // fsttm-live audio.MaxGain
class NinaBubbleCard extends NinaBase {
  get css() {
    return `.plan { width: 100%; display: block; border-radius: 12px; background: rgba(0,0,0,.35); touch-action: none; cursor: crosshair; }
      .plan .grid { stroke: rgba(255,255,255,.08); stroke-width: .02; }
      .plan .wall { fill: none; stroke: rgba(255,255,255,.35); stroke-width: .05; }
      .plan .edge { fill: none; stroke: #f0a37f; stroke-width: .05; }
      .plan .limit { fill: none; stroke: rgba(255,255,255,.3); stroke-width: .03; stroke-dasharray: .12 .1; }
      .plan .ripple { fill: none; stroke: #f0a37f; stroke-width: .04; }
      .plan text { fill: rgba(255,255,255,.7); font: .22px system-ui, sans-serif; }
      .plan .pt { fill: #fff; } .plan .who { fill: #7fc7f0; }
      .read { font-variant-numeric: tabular-nums; }
      .row button { padding: 8px 14px; } .row input.d { flex: none; width: 64px; }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    this.W = this.c.room || 5; this.H = this.c.depth || Math.round(this.W * 0.7 * 10) / 10;
    const W = this.W, H = this.H, nx = 0.25, ny = H / 2;
    this.at = [nx, ny];
    const el = this.frame("music", 2, "mdi:surround-sound", "Sound bubble", "how far her voice and the music carry");
    let grid = "";
    for (let x = 1; x < W; x++) grid += `<line class="grid" x1="${x}" y1="0" x2="${x}" y2="${H}"/>`;
    for (let y = 1; y < H; y++) grid += `<line class="grid" x1="0" y1="${y}" x2="${W}" y2="${y}"/>`;
    el.innerHTML = `
      <svg class="plan" viewBox="-0.1 -0.1 ${W + 0.2} ${H + 0.2}">
        <defs><radialGradient id="glow"><stop offset="0" stop-color="#d97757" stop-opacity=".55"/><stop offset="1" stop-color="#d97757" stop-opacity=".08"/></radialGradient>
          <clipPath id="room"><rect x="0" y="0" width="${W}" height="${H}"/></clipPath></defs>
        ${grid}
        <g clip-path="url(#room)">
          <circle class="limit" cx="${nx}" cy="${ny}" r="4"/>
          <circle class="fill" cx="${nx}" cy="${ny}" r="1" fill="url(#glow)"/>
          ${[0, 1, 2].map((i) => `<circle class="ripple" cx="${nx}" cy="${ny}" r="0"><animate attributeName="r" from="0" to="1" dur="3s" begin="${i}s" repeatCount="indefinite"/><animate attributeName="opacity" from=".9" to="0" dur="3s" begin="${i}s" repeatCount="indefinite"/></circle>`).join("")}
          <circle class="edge" cx="${nx}" cy="${ny}" r="1"/>
          <g class="pts"></g>
          <circle class="who" cx="-9" cy="${ny}" r=".12"/>
        </g>
        <rect class="wall" x="0" y="0" width="${W}" height="${H}"/>
        <rect x="${nx - 0.12}" y="${ny - 0.22}" width=".16" height=".44" rx=".04" fill="#d97757"/>
        <text x="${nx + 0.1}" y="${ny + 0.55}">Nina</text>
        <text x="${W - 0.55}" y="${H - 0.12}">${W} m</text>
      </svg>
      <div class="row"><span class="read r"></span></div>
      <div class="row"><button class="ghost minus" title="quieter: her last words again">−</button><button class="ghost plus" title="louder: her last words again">+</button>
        <button class="ghost hear">▶ Hear her</button><span class="note msg"></span></div>
      <div class="row"><label>Comfortable at</label><input class="d" type="number" min="0.5" max="12" step="0.1" value="2"> m
        <button class="here save" title="she is comfortable at this distance: the point is kept">Save</button><button class="ghost reset" title="forget the distance points">Reset</button></div>
      <div class="note">Drag the bubble's edge, or − and +: her voice and the music carry to it. To calibrate, stand where you sit, size the bubble until she is comfortable there, then Save. The dashed ring is the echo canceller's limit.</div>`;
    // the ripples run only while the plan is on screen: SVG's own animations tick every frame wherever the card is
    // (on a page not shown, in a WebView behind the lock screen): a quarter of the Fire 7's core, 2026-12-11
    const plan = el.querySelector("svg.plan");
    plan.pauseAnimations();
    new IntersectionObserver(([e]) => (e.isIntersecting ? plan.unpauseAnimations() : plan.pauseAnimations())).observe(plan);
    const q = (s) => this.root.querySelector(s);
    const svg = q(".plan");
    const say = (t) => { q(".msg").textContent = t; clearTimeout(this.tm); this.tm = setTimeout(() => (q(".msg").textContent = ""), 4000); };
    const point = (e) => { const p = svg.createSVGPoint(); p.x = e.clientX; p.y = e.clientY; const m = p.matrixTransform(svg.getScreenCTM().inverse()); return Math.hypot(m.x - nx, m.y - ny); };
    let drag = false;
    svg.addEventListener("pointerdown", (e) => { drag = true; svg.setPointerCapture(e.pointerId); this.draw(point(e)); });
    svg.addEventListener("pointermove", (e) => drag && this.draw(point(e)));
    svg.addEventListener("pointerup", async (e) => {
      if (!drag) return; drag = false;
      const b = this.clamp(point(e));
      try { const r = await P.prefs({ bubble: Math.round(b * 100) / 100 }); if (r.error) throw r.error; await P.act("sample").catch(() => {}); }
      catch (err) { say(String(err)); }
      this.load();
    });
    const act = (a, arg) => P.act(a, arg || "").then((r) => { if (r?.error) say(r.error); setTimeout(() => this.load(), 300); return r; }).catch((e) => { say(String(e)); return { error: e }; });
    q(".minus").addEventListener("click", () => act("quieter"));
    q(".plus").addEventListener("click", () => act("louder"));
    q(".hear").addEventListener("click", () => act("sample"));
    q(".d").addEventListener("input", () => { this.dTyped = true; });
    q(".here").addEventListener("click", () => act("bubble_here", q(".d").value).then((r) => { if (!r?.error) { say("saved"); this.dTyped = false; } }));
    q(".reset").addEventListener("click", () => act("bubble_reset"));
    this.load();
    this.tw = setInterval(() => this.who(), 5000);
  }
  disconnectedCallback() { clearInterval(this.tw); }
  connectedCallback() { if (this.root && !this.tw) this.tw = setInterval(() => this.who(), 5000); }
  slope() { return this.p?.bubble_slope || 6; }
  off() { return this.p?.bubble_offset || 0; } // the distance calibration's dB at 1 m
  max() { return Math.pow(2, (MAX_GAIN - this.off()) / this.slope()); }
  clamp(b) { return Math.max(0.5, Math.min(this.max(), b)); }
  load() {
    return P.state().then((s) => { this.p = s.prefs || {}; this.draw(this.p.bubble || 1); this.who(); })
      .catch(() => (this.root.querySelector(".r").textContent = "her panel is not reachable"));
  }
  draw(b) {
    const q = (s) => this.root.querySelector(s);
    b = this.clamp(b);
    for (const c of this.root.querySelectorAll(".fill, .edge")) c.setAttribute("r", b);
    for (const a of this.root.querySelectorAll(".ripple animate[attributeName=r]")) a.setAttribute("to", b);
    q(".limit").setAttribute("r", this.max());
    const g = this.off() + this.slope() * Math.log2(b);
    q(".r").textContent = `${b.toFixed(1)} m · ${g >= 0 ? "+" : ""}${g.toFixed(1)} dB over the minimum · ${this.slope()} dB per doubling · limit ${this.max().toFixed(1)} m`;
    const [nx, ny] = this.at;
    q(".pts").innerHTML = (this.p?.bubble_points || []).map(([d], i) => {
      const a = (i % 5 - 2) * 0.35; // fanned out, so points at one distance stay apart
      return `<circle class="pt" cx="${nx + d * Math.cos(a)}" cy="${ny + d * Math.sin(a)}" r=".07"><title>${d} m</title></circle>`;
    }).join("");
  }
  // the person, from the radar (her panel's presence events), on her axis
  who() {
    P.recent().then((r) => {
      const ev = (r || []).filter((e) => e.ev === "presence").pop();
      const d = ev?.distance;
      const c = this.root.querySelector(".who");
      // the field follows the radar until the person types in it (it was reset every 5 s to a stale 0.5 m:
      // the user, 2026-11-26); Save gives it back to the radar
      if (d && ev.kind !== "left") { c.setAttribute("cx", this.at[0] + d); if (!this.dTyped) this.root.querySelector(".d").value = (+d).toFixed(1); }
      else c.setAttribute("cx", -9);
    }).catch(() => {});
  }
}

// ---- photos and videos ------------------------------------------------------------------------
// The office's gallery and videos (the user, 2026-11-26: Home Assistant's own media, no media system of
// ours). Photos: Home Assistant's Google Photos integration (since March 2025 Google lets an app see only
// what it uploaded: the albums Nina made and filled), browsed and resolved through its media source; a
// resolved address lasts about an hour, so each photo is resolved as it is shown. Videos: YouTube's
// player, embedded from youtube-nocookie.com, muted and looping by default (a referrer sent: YouTube's
// player refuses without one).
const NEXT_AGAIN = 2500; // ms: a second "next" this soon after one (held) starts the slideshow again
class NinaPhotosCard extends HTMLElement {
  setConfig(c) {
    this.c = Object.assign({ album: "Nina's gallery", interval: 10, title: "Gallery", icon: "mdi:image-multiple", height: "320px" }, c || {});
    if (this.root) return;
    this.root = mount(this, `<style>
      ha-card { padding: 0; height: var(--h); }
      .pic { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; opacity: 0; transition: opacity 1.4s ease; }
      .pic.on { opacity: 1; }
      .bar { position: absolute; left: 0; right: 0; top: 0; padding: 12px 16px;
             background: linear-gradient(to bottom, rgba(10,8,7,.7), transparent); }
      .count { position: absolute; right: 14px; bottom: 10px; font-size: .8em; color: rgba(255,255,255,.75); }
      .add { position: absolute; left: 12px; bottom: 8px; display: flex; align-items: center; gap: 6px; z-index: 2; }
      .add button { height: 34px; padding: 0 14px; border-radius: 17px; border: 0; background: rgba(20,16,14,.72); color: #fff; font: inherit; font-size: .88em; cursor: pointer; }
      .add button.go { background: var(--primary-color, #d97757); }
      .add input { width: 12em; height: 34px; padding: 0 12px; border-radius: 17px; border: 1px solid rgba(255,255,255,.4); background: rgba(20,16,14,.72); color: #fff; font: inherit; font-size: .88em; }
      .add [hidden], .qr[hidden] { display: none; }
      .note2 { font-size: .82em; color: #fff; text-shadow: 0 1px 3px #000; }
      .qr { position: absolute; inset: 0; z-index: 3; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px;
            background: rgba(10,8,7,.82); color: #fff; text-align: center; padding: 12px; }
      .qr img { width: min(56%, 220px); aspect-ratio: 1; background: #fff; padding: 8px; border-radius: 10px; }
      .qr a { color: #f0c2ad; font-size: .85em; }
    </style><ha-card><img class="pic" alt=""><img class="pic" alt="">
      <div class="bar"><div class="head"><div class="icon"><ha-icon icon="${this.c.icon}"></ha-icon></div>
        <div><div class="title">${this.c.title}</div><div class="sub">${this.c.album}</div></div></div></div>
      <div class="count"></div>
      <div class="add"><button class="open" title="Add photos: pick them in Google Photos with your phone, she copies them into an album">+ Add photos</button>
        <input class="album" hidden type="text" placeholder="album, e.g. New Year" aria-label="the album the photos go to" enterkeyhint="go">
        <button class="go" hidden>Pick</button><button class="no" hidden title="Cancel">✕</button><span class="note2"></span></div>
      <div class="qr" hidden><img alt="QR code: open Google Photos' picker"><div class="qn"></div>
        <div><a class="ql" target="_blank" rel="noopener">open the picker here</a></div><button class="qx">Close</button></div></ha-card>`);
    this.root.querySelector("ha-card").style.setProperty("--h", this.c.height);
    this.addPhotos();
  }
  // Add photos on the gallery (the user, 2026-12-07: the natural place to share photos, not her settings; and a
  // collection, "New Year", not mixed with the rest, shown later by name): the album shown or one typed (made if new);
  // Google Photos' picker's QR over the photos; when they are copied, that album is shown.
  addPhotos() {
    const q = (x) => this.root.querySelector(x), name = q(".album"), note = q(".note2");
    const form = (on) => { q(".open").hidden = on || this.c.add === false; name.hidden = q(".go").hidden = q(".no").hidden = !on; };
    const say = (t) => { note.textContent = t; clearTimeout(this.noteTm); this.noteTm = setTimeout(() => (note.textContent = ""), 6000); };
    const go = () => {
      const album = name.value.trim() || this.c.album;
      form(false); say("opening the picker…");
      P.act("pick_photos", album).then((r) => { if (r?.error) say("no picker: " + r.error); }).catch(() => say("her panel is not reachable"));
    };
    this.openAdd = () => { name.value = this.c.album; form(true); name.focus(); name.select(); }; // also its large view's button
    q(".open").addEventListener("click", this.openAdd);
    form(false);
    q(".go").addEventListener("click", go);
    q(".no").addEventListener("click", () => form(false));
    name.addEventListener("keydown", (e) => { if (e.key === "Enter") go(); else if (e.key === "Escape") form(false); });
    q(".qx").addEventListener("click", () => { q(".qr").hidden = true; P.act("pick_photos_cancel", "").catch(() => {}); });
    stageStream(PANEL).addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev !== "photos_pick") return;
      if (e.state === "open" && e.png) {
        q(".qr").hidden = false; q(".qr img").src = e.png; q(".ql").href = e.uri || "";
        q(".qn").textContent = `Scan with your phone: pick photos for “${e.album || this.c.album}”, then press Done.`;
      } else if (e.state === "copying") q(".qn").textContent = `Copying the photos into “${e.album}”…`;
      else {
        q(".qr").hidden = true;
        say(e.state === "done" ? `${e.copied || 0} added to ${e.album}` : e.state === "expired" ? "the picker expired: try again" :
          e.state === "cancelled" ? "picker closed" : "not added: " + (e.error || e.state));
        if (e.state === "done" && e.copied && e.album) { this.c = Object.assign({}, this.c, { album: e.album }); this.items = null; this.load(); } // the album they went to
      }
    });
  }
  set hass(h) { this._hass = h; if (!this.items && !this.loading) this.load(); }
  // off Home Assistant (her own screens): her panel's album_photos, her own Google album
  connectedCallback() { if (this.items && !this.tm) this.next(); else if ((this.c.scenes || !document.querySelector("home-assistant")) && !this.items && !this.loading) this.load(); }
  disconnectedCallback() { clearTimeout(this.tm); this.tm = null; }
  async load() {
    this.loading = true;
    const ws = (id) => this._hass.callWS({ type: "media_source/browse_media", media_content_id: id });
    if (this.c.scenes) { // the Codex scenes (www/nina/scenes): the gallery where there is no Google Photos (Pascal)
      const sc = await fetch(`${ASSETS}scenes/scenes.json`).then((r) => r.json()).catch(() => ({ frames: {} }));
      this.items = Object.entries(sc.frames || {}).flatMap(([k, n]) => Array.from({ length: n }, (_, i) => `${ASSETS}scenes/${k}/${i + 1}.webp`));
      this.root.querySelector(".sub").textContent = this.c.sub || "Nina's scenes";
    } else if (!this._hass) { // her own screens: the album from her panel (nina-live stage/photos.go), her scenes if none
      const got = await new Promise((res) => {
        const s = stageStream(PANEL), t = setTimeout(() => { s.removeEventListener("ev", on); res(null); }, 30000);
        function on(m) { const e = JSON.parse(m.data); if (e.ev === "album_photos") { clearTimeout(t); s.removeEventListener("ev", on); res(e); } }
        s.addEventListener("ev", on);
        P.act("album_photos", this.c.album).then((r) => { if (r?.error) { clearTimeout(t); s.removeEventListener("ev", on); res({ error: r.error }); } });
      });
      if (got?.photos?.length) { this.items = got.photos; this.root.querySelector(".sub").textContent = got.album || this.c.album; this.refresh(); }
      else { this.c.scenes = true; this.loading = false; this.tries = 0; return this.load(); }
    } else try {
      const root = await ws("media-source://google_photos");
      for (const acct of root.children || []) {
        const albums = await ws(acct.media_content_id);
        const key = (t) => String(t || "").toLowerCase().replace(/['’‘`]/g, "").replace(/\s+/g, " ").trim(); // "Nina's Gallery" as said
        const al = (albums.children || []).find((a) => key(a.title) === key(this.c.album));
        if (!al) continue;
        const pics = await ws(al.media_content_id);
        this.items = (pics.children || []).filter((p) => p.media_class === "image").map((p) => p.media_content_id);
        break;
      }
    } catch (e) { this.root.querySelector(".sub").textContent = "Google Photos: " + (e.message || e); }
    this.loading = false;
    if (!this.items?.length) {
      // Google Photos' first answer after Home Assistant restarted came back empty (pero, 2026-11-26):
      // twice more, 4 s apart, before saying so
      if ((this.tries = (this.tries || 0) + 1) < 3) { setTimeout(() => this.isConnected && this.load(), 4000); return; }
      this.root.querySelector(".sub").textContent = `no album "${this.c.album}"`; return;
    }
    for (let i = this.items.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [this.items[i], this.items[j]] = [this.items[j], this.items[i]]; }
    this.i = -1; this.at = null; this.next();
  }
  refresh() { // Google's URLs last an hour: the album again before then, the place kept
    clearTimeout(this.tRefresh);
    this.tRefresh = setTimeout(async () => {
      if (!this.isConnected) return;
      const s = stageStream(PANEL);
      const on = (m) => { const e = JSON.parse(m.data); if (e.ev === "album_photos" && e.photos?.length) { s.removeEventListener("ev", on); this.items = e.photos; this.refresh(); } };
      s.addEventListener("ev", on);
      P.act("album_photos", this.c.album).catch(() => {});
    }, 50 * 60000);
  }
  // The slideshow's machine (the user, 2026-11-27): "show" (a photo every interval) or "browse" (held).
  //   back            → browse, the previous photo
  //   next  in show   → the next photo, the interval again from now
  //   next  in browse → the next photo, still held; a second next within NEXT_AGAIN → show again
  //   play            → show ↔ browse (the stage's ⏸ ▶)
  // onMode(mode) tells whoever shows its buttons (the stage's ⏸ ▶ follow it).
  get mode() { return this.paused ? "browse" : "show"; }
  fsm(ev) {
    const was = this.mode, now = Date.now();
    if (ev === "back") { this.paused = true; this.lastNext = 0; this.step(-1); }
    else if (ev === "next") {
      if (this.paused && this.lastNext && now - this.lastNext < NEXT_AGAIN) { this.paused = false; this.lastNext = 0; }
      else this.lastNext = this.paused ? now : 0;
      this.step(1);
    } else if (ev === "play") { this.paused = !this.paused; this.lastNext = 0; if (this.paused) clearTimeout(this.tm); else this.next(); }
    if (this.mode !== was) this.onMode?.(this.mode);
    return this.mode;
  }
  // step: d photos on (-1 the previous) from the one shown: shown when it has loaded, the interval (in show) again from now
  step(d) { if (!this.items?.length) return; this.next(d); }
  pause(on) { if (this.paused !== on) this.fsm("play"); }
  // next: d photos on from the one shown (this.at), as her face's stage steps (nina-card.js stageStep; R10 S4,
  // 2026-12-23): this.i is the place on its way, this.at the place of the picture shown, set when it has loaded; they
  // differ while a picture resolves or loads, and a step then goes on from the picture the person sees.
  async next(d = 1) {
    clearTimeout(this.tm);
    if (!this.isConnected || !this.items?.length) return;
    const n = this.items.length;
    this.i = ((this.at ?? this.i) + d + 2 * n) % n;
    const want = this.i;
    try {
      const id = this.items[want];
      const r = id.startsWith("/") || id.startsWith("http") ? { url: id } : await this._hass.callWS({ type: "media_source/resolve_media", media_content_id: id });
      if (this.i !== want) return; // another step since: its picture, not this one
      const [a, b] = this.root.querySelectorAll(".pic");
      const show = a.classList.contains("on") ? b : a, hide = show === a ? b : a;
      show.onload = () => { if (this.i !== want) return; show.classList.add("on"); hide.classList.remove("on"); this.at = want; };
      show.src = r.url;
      this.root.querySelector(".count").textContent = `${want + 1} / ${n}`;
    } catch (e) { this.at = null; /* this one failed: the next goes on from it */ }
    if (!this.paused) this.tm = setTimeout(() => this.next(), this.c.interval * 1000);
  }
  getCardSize() { return 6; }
}

class NinaVideoCard extends HTMLElement {
  setConfig(c) {
    this.c = Object.assign({ title: "Videos", icon: "mdi:youtube", mute: true, autoplay: true, loop: true, height: "320px", close: false }, c || {});
    if (!this.c.playlist && !this.c.video) throw new Error("nina-video-card: playlist or video");
    // enablejsapi: the player takes commands from this page (her controls below; the user, 2026-11-26:
    // previous, next, play, mute, close)
    const q = new URLSearchParams({ autoplay: this.c.autoplay ? 1 : 0, mute: this.c.mute ? 1 : 0, loop: this.c.loop ? 1 : 0,
      playsinline: 1, rel: 0, modestbranding: 1, controls: 0, enablejsapi: 1, origin: location.origin });
    let src;
    if (this.c.playlist) { q.set("list", this.c.playlist); src = `https://www.youtube-nocookie.com/embed/videoseries?${q}`; }
    else { if (this.c.loop) q.set("playlist", this.c.video); src = `https://www.youtube-nocookie.com/embed/${this.c.video}?${q}`; }
    this.muted = !!this.c.mute; this.playing = !!this.c.autoplay;
    this.root = mount(this, `<style>
      ha-card { padding: 0; height: var(--h); background: #000; }
      iframe { position: absolute; inset: 0; width: 100%; height: calc(100% - 52px); border: 0; }
      .bar { position: absolute; left: 0; top: 0; padding: 12px 16px; pointer-events: none; }
      .ctl { position: absolute; left: 0; right: 0; bottom: 0; height: 52px; display: flex; align-items: center; justify-content: center;
             gap: 10px; background: linear-gradient(to top, rgba(20,16,14,.95), rgba(20,16,14,.75)); }
      .ctl button { width: 44px; height: 40px; padding: 0; border-radius: 999px; background: rgba(255,255,255,.12); font-size: 18px; line-height: 40px; }
      .ctl button.main { width: 56px; background: var(--primary-color, #d97757); }
      .ctl .x { position: absolute; right: 10px; }
    </style><ha-card><iframe allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowfullscreen
      referrerpolicy="strict-origin-when-cross-origin" title="${this.c.title}" src="${src}"></iframe>
      ${this.c.show_title ? `<div class="bar"><div class="head"><div class="icon"><ha-icon icon="${this.c.icon}"></ha-icon></div><div class="title">${this.c.title}</div></div></div>` : ""}
      <div class="ctl">
        <button data-f="previousVideo" title="Previous">⏮</button>
        <button class="main" data-f="play" title="Play or pause">⏸</button>
        <button data-f="nextVideo" title="Next">⏭</button>
        <button data-f="mute" title="Sound on or off">🔇</button>
        ${this.c.close ? `<button class="x" data-f="close" title="Close">✕</button>` : ""}
      </div></ha-card>`);
    this.root.querySelector("ha-card").style.setProperty("--h", this.c.height);
    const fr = this.root.querySelector("iframe");
    const cmd = this.cmd = (func, args = []) => fr.contentWindow?.postMessage(JSON.stringify({ event: "command", func, args }), "*");
    fr.addEventListener("load", () => fr.contentWindow?.postMessage(JSON.stringify({ event: "listening", id: 1 }), "*"));
    this.root.querySelectorAll(".ctl button").forEach((b) => b.addEventListener("click", () => {
      const f = b.dataset.f;
      if (f !== "mute") Stage.keeper().touched(this); // the person's: what the hush paused is theirs now
      if (f === "play") cmd(this.playing ? "pauseVideo" : "playVideo");
      else if (f === "mute") cmd(this.muted ? "unMute" : "mute"), this.show(undefined, !this.muted);
      else if (f === "close") this.close();
      else cmd(f);
    }));
    this.onMsg = (e) => { // the player's state: the play and mute buttons follow it
      if (e.source !== fr.contentWindow) return;
      let d; try { d = JSON.parse(e.data); } catch { return; }
      const info = d.info || {};
      this.show(info.playerState !== undefined ? info.playerState === 1 || info.playerState === 3 : undefined, info.muted);
    };
  }
  show(playing, muted) {
    if (playing !== undefined) { this.playing = playing; this.root.querySelector('[data-f="play"]').textContent = playing ? "⏸" : "▶"; }
    if (muted !== undefined) { this.muted = muted; this.root.querySelector('[data-f="mute"]').textContent = muted ? "🔇" : "🔊"; }
  }
  // close: her own screen's home page (this dashboard's), in Home Assistant's navigation (no reload)
  close() {
    const home = location.pathname.replace(/\/[^/]*$/, "/home") + location.search;
    history.pushState(null, "", home);
    window.dispatchEvent(new CustomEvent("location-changed", { detail: { replace: false } }));
  }
  connectedCallback() { window.addEventListener("message", this.onMsg); Stage.players.add(this); } // paused by the hush too (Stage.hushEv)
  disconnectedCallback() { window.removeEventListener("message", this.onMsg); Stage.players.delete(this); }
  set hass(h) {}
  getCardSize() { return 6; }
}


// ---- the stage: videos and photos on request (the user, 2026-11-26) --------------------------------
// Not cards on the screen all the time: a picture in picture over the right side of Nina's screen,
// large (more room than a card) or shrunk to a corner, closed with its ✕. It opens when she is asked
// (her tool "screen": show videos, photos, or close) or from its launchers, a slim row in her right
// column. Videos: YouTube's player with its own controls (previous, play, next, a volume slider,
// mute), paused while the person and she talk (her panel's hush) and played on when she sleeps
// (continue; nina-hush.js), as the radio is; the radio paused while one plays. Photos: the gallery (nina-photos-card) with previous, pause, next. While a
// video plays the screen stays awake (Firefox holds it); closed, nothing does.
//
//   type: custom:nina-stage-card
//   videos: {playlist: PLSh0S6uPqqgA}          # or video: <id>
//   photos: {album: "Nina's gallery", interval: 10}
//   pause: media_player.music_player_daemon    # paused when a video starts, only where her panel does not take
//                                              # stage_audio (an older Nina): her rules decide it now
//
// One sound at a time (the user, 2026-11-29): the stage tells Nina when a video plays with its sound and when it
// stops (her action stage_audio, "SCREEN on|off", again every 30 s while on). Her music's rules pause the radio for
// it and bring it back after; while it is heard her voice wants her name for every turn (the mic hears the song).
// sideOfFaceStage: this page is the side page inside her shell, and the shell's face card has the stage (a narrow screen)
function sideOfFaceStage() {
  try { return window.parent !== window && !!window.parent.__ninaShell?.faceStage; } catch { return false; }
}
const stageStream = (panel) => port(panel).stream(); // her panel's one stream a page (nina-port.js)

const Stage = window.__ninaStage ||= {
  conf: null, el: null, what: null, big: true, vol: 60,
  players: new Set(), // the video cards on this page (nina-video-card): paused by the hush too
  keeper() { return (this.hushK ||= hushKeeper()); },
  // hushEv: her panel's hush (on) and continue: what plays on this page paused, then played on (nina-hush.js)
  hushEv(on) {
    const k = this.keeper();
    if (on) {
      const el = this.el, ps = [...this.players].map((c) => c.cmd && youTube(c, c.cmd, () => !!c.playing, () => c.isConnected));
      if (el && this.what === "videos" && this.cmd) ps.push(youTube(el, this.cmd, () => !!this.playing, () => this.el === el && this.what === "videos"));
      if (this.root) ps.push(...mediaElements(this.root.querySelector(".body"), k));
      k.hush(ps);
    } else k.continue();
    this.audio();
  },
  sid: "s" + Math.random().toString(36).slice(2, 8), heard: false, beat: null, // this screen, and what it told Nina
  cards: {}, confs: {}, // the docked cards (nina-media-card) and their configs, by what they show
  own: null, // her own: what it shows where no card configures it (nina-pages.js stageOwn; set by the page that stands it)
  cfg(what) { return this.confs[what] || this.conf?.[what] || this.own?.[what]; },
  // stand: this page holds her stage with no card of it (her side page beside her): her own sources, her panel's events
  stand(own, panel) { this.own = own; this.listen(panel); },
  pauseOf(what) { return this.confs[what + ":pause"] || this.conf?.pause; },
  // where it flies: large over the right side (all of a narrow page: her own screen's right half), or
  // small in the corner
  rect(big) {
    const W = innerWidth, H = innerHeight, m = 8;
    if (this.full) return { left: 0, top: 0, width: W, height: H }; // full screen (the user, 2026-11-28)
    if (big) { const w = W < 760 ? W - 2 * m : Math.round(W * 0.64); return { left: W - m - w, top: m, width: w, height: H - 2 * m }; }
    const w = Math.round(W < 760 ? W * 0.62 : W * 0.34); const h = Math.round(w * 9 / 16 + 52);
    return { left: W - m - w, top: H - m - h, width: w, height: h };
  },
  place(r) { const p = this.root?.querySelector(".pip"); if (p) for (const k of ["left", "top", "width", "height"]) p.style[k] = r[k] + "px"; },
  docked(what) { const c = this.cards[what]; return c && c.isConnected && c.getBoundingClientRect().width > 0 ? c : null; },
  hass() { return document.querySelector("home-assistant")?.hass; },
  listen(panel) {
    if (this.panel) return;
    this.panel = panel;
    // the device runs low on memory (Nina Pocket): a video not playing, or behind a dark screen when it is critical, is closed
    addEventListener("nina-low-memory", (e) => { if (this.what === "videos" && (!this.playing || (e.detail === "critical" && document.hidden))) this.close(true); });
    const s = stageStream(panel);
    s.addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev === "hush" || e.ev === "continue") { this.hushEv(e.ev === "hush"); return; }
      if (e.ev === "stage" && sideOfFaceStage()) return; // her face's stage shows them (the shell on a narrow screen): one stage, not two
      if (e.ev === "stage") { // what her screen tool found: videos (ids), a playlist, an album
        if (e.show === "close") this.close();
        else if (this.el && (e.show === "full" || e.show === "window")) { if (!!this.full !== (e.show === "full")) this.act("full"); }
        else if (this.el && ({ next: 1, previous: 1, pause: 1, play: 1 })[e.show]) { // on what is shown: its ⏭ ⏮ ⏸ ▶
          if (e.show === "next" || e.show === "previous") this.act(e.show === "next" ? "next" : "prev");
          else if ((e.show === "pause") === !!this.playing) this.act("play");
        }
        else if (e.show === "videos" || e.show === "photos") this.open(e.show, { videos: e.videos, playlist: e.playlist, album: e.album, title: e.title });
        return;
      }
      if (e.ev === "attention" && e.awake === false && e.told) { this.close(); return; } // told to sleep: closed (asleep by itself: kept)
      if (e.ev !== "tool" || e.name !== "screen") return;
      const a = e.args || {};
      if (a.query || a.playlist || a.album) return; // its stage event says what (an older nina-live: the plain one)
      if (a.show === "close") this.close(); else if (a.show === "videos" || a.show === "photos") this.open(a.show);
    });
  },
  open(what, opts) {
    const o = opts && (opts.videos?.length || opts.playlist || opts.album) ? opts : null; // something found, not the card's own
    if (!this.cfg(what) && !o) return;
    if (this.what === what && !o) { if (!this.big) this.act("size"); return; }
    this.opts = o;
    this.close(true);
    this.what = what;
    const host = document.createElement("div");
    host.id = "nina-stage";
    const root = host.attachShadow({ mode: "open" });
    root.innerHTML = `<style>
      .pip { position: fixed; z-index: 9000; background: #000; border-radius: 16px; overflow: hidden;
             box-shadow: 0 6px 28px rgba(0,0,0,.6); font: 15px system-ui, sans-serif;
             transition: left .45s cubic-bezier(.2,.8,.2,1), top .45s cubic-bezier(.2,.8,.2,1), width .45s cubic-bezier(.2,.8,.2,1),
                         height .45s cubic-bezier(.2,.8,.2,1), border-radius .45s ease, opacity .3s ease; }
      .pip.docked { border-radius: 12px; }
      .pip.docked .ctl { opacity: 0; } .ctl { transition: opacity .3s ease .2s; }
      .body { position: absolute; left: 0; right: 0; top: 0; bottom: 52px; }
      .body iframe, .body > * { width: 100%; height: 100%; border: 0; display: block; }
      .ctl { position: absolute; left: 0; right: 0; bottom: 0; height: 52px; display: flex; align-items: center; gap: 8px; padding: 0 10px;
             background: linear-gradient(to top, rgba(20,16,14,.97), rgba(20,16,14,.8)); color: #f3ece6; }
      button { width: 42px; height: 38px; border: 0; border-radius: 999px; background: rgba(255,255,255,.13); color: inherit; font-size: 17px; cursor: pointer; }
      button.main { width: 54px; background: #d97757; color: #fff; }
      button.addp { width: auto; padding: 0 14px; font-size: 14px; }
      .pip.small button.addp { padding: 0 10px; }
      .sp { flex: 1; }
      input[type=range] { width: 22%; min-width: 90px; accent-color: #d97757; }
      .pip.small input[type=range] { display: none; }
      .pip.full, .pip:fullscreen { border-radius: 0; left: 0 !important; top: 0 !important; width: 100% !important; height: 100% !important; }
    </style><div class="pip"><div class="body"></div><div class="ctl">
      <button data-f="prev" title="Previous">⏮</button><button class="main" data-f="play" title="Play or pause">⏸</button>
      <button data-f="next" title="Next">⏭</button>
      ${what !== "videos" ? `<button data-f="add" class="addp" title="Add photos: pick them in Google Photos with your phone, into an album">+ Add photos</button>` : ""}
      ${what === "videos" ? `<button data-f="mute" title="Sound on or off">🔊</button><input type="range" min="0" max="100" value="${this.vol}" title="Volume">` : ""}
      <span class="sp"></span><button data-f="full" title="Full screen"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5"/></svg></button><button data-f="size" title="Smaller or larger"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 4H4v5M15 20h5v-5M4 4l7 7M20 20l-7-7"/></svg></button><button data-f="close" title="Close">✕</button></div></div>`;
    this.root = root;
    const body = root.querySelector(".body");
    const pip = root.querySelector(".pip");
    pip.classList.toggle("small", !this.big);
    if (what === "videos") this.video(body); else this.photos(body);
    root.querySelectorAll("button").forEach((b) => b.addEventListener("click", () => this.act(b.dataset.f)));
    root.querySelector("input")?.addEventListener("input", (ev) => { this.vol = +ev.target.value; this.muted = false; this.volume(); });
    // it flies out of its card (where one is docked on this page), or appears where it goes
    const card = this.docked(what);
    if (card) { const r = card.getBoundingClientRect(); this.place(r); pip.classList.add("docked"); card.away(true); }
    else { this.place(this.rect(this.big)); pip.style.opacity = 0; }
    document.body.appendChild(host);
    this.el = host;
    requestAnimationFrame(() => requestAnimationFrame(() => { pip.classList.remove("docked"); pip.style.opacity = 1; this.place(this.rect(this.big)); }));
    this.onResize ||= () => this.place(this.rect(this.big));
    this.onFs ||= () => { if (!document.fullscreenElement && this.full && this.root) this.act("full"); }; // Esc: back to the card
    document.addEventListener("fullscreenchange", this.onFs);
    // Escape closes it, as every card opened large (nina-expand.js; the user, 2026-12-10: only videos and photos did
    // not): from the page's full screen back to its window first (the browser's own full screen ends on Escape itself:
    // onFs). Keys typed into the video's own frame are YouTube's: a click on the page outside it gives them back.
    this.onKey ||= (e) => {
      if (e.key !== "Escape" || !this.el || document.fullscreenElement) return;
      if (this.full) this.act("full"); else this.close();
    };
    document.addEventListener("keydown", this.onKey);
    addEventListener("resize", this.onResize);
  },
  video(body) {
    const c = this.cfg("videos") || {};
    const o = this.opts || {};
    // muted at the start: unmuted at the slider's level once the player is ready (no second at YouTube's own)
    const q = new URLSearchParams({ autoplay: 1, mute: 1, loop: 1, playsinline: 1, rel: 0, modestbranding: 1, controls: 0, enablejsapi: 1, origin: location.origin });
    let src;
    if (o.videos?.length) { q.set("playlist", o.videos.join(",")); src = `https://www.youtube-nocookie.com/embed/${o.videos[0]}?${q}`; } // a search's: ⏮ ⏭ go through them
    else if (o.playlist || c.playlist) { q.set("list", o.playlist || c.playlist); src = `https://www.youtube-nocookie.com/embed/videoseries?${q}`; }
    else { q.set("playlist", c.video); src = `https://www.youtube-nocookie.com/embed/${c.video}?${q}`; }
    body.innerHTML = `<iframe allow="autoplay; encrypted-media; fullscreen" referrerpolicy="strict-origin-when-cross-origin" title="Videos" src="${src}"></iframe>`;
    const fr = body.querySelector("iframe");
    this.cmd = (func, args = []) => fr.contentWindow?.postMessage(JSON.stringify({ event: "command", func, args }), "*");
    // the handshake, as YouTube's own API does it: "listening" again until the player answers (at the
    // iframe's load it is not ready yet); its first answer: the slider's volume, and play
    this.playing = false; this.muted = false;
    const hello = setInterval(() => fr.contentWindow?.postMessage(JSON.stringify({ event: "listening", id: 1 }), "*"), 400);
    let ready = false;
    this.onMsg = (e) => {
      if (e.source !== fr.contentWindow) return;
      let d; try { d = JSON.parse(e.data); } catch { return; }
      if (!ready) { ready = true; clearInterval(hello); this.volume(); this.cmd("playVideo"); }
      const i = d.info || {};
      if (i.playerState !== undefined) { this.playing = i.playerState === 1 || i.playerState === 3; this.mark(); }
      if (i.videoData?.video_id) { localStorage.setItem("nina-last-video", i.videoData.video_id); this.cards.videos?.thumb?.(); }
    };
    this.stopHello = () => clearInterval(hello);
    window.addEventListener("message", this.onMsg);
  },
  // audio: whether this screen's video is heard (playing, not muted, not at nothing), told to Nina on each change
  audio(gone) {
    const on = !gone && this.what === "videos" && (!!this.playing || this.keeper().holds(this.el)) && !this.muted && this.vol > 0; // held by the hush: still its program
    if (on === this.heard) return;
    this.heard = on;
    clearInterval(this.beat);
    this.beat = null;
    const tell = () => port(this.panel).act("stage_audio", `${this.sid} ${this.heard ? "on" : "off"}`, { keepalive: true })
      .then((r) => { if (r?.error) this.fallback(); }).catch(() => this.fallback());
    tell();
    if (on) this.beat = setInterval(tell, 30000);
  },
  // fallback: her panel did not take it (an older Nina, or unreachable): the stage pauses the radio itself, as it did
  fallback() {
    const pause = this.pauseOf("videos");
    if (!pause || !this.heard) return;
    const h = this.hass(), st = h?.states[pause]?.state;
    if (st === "playing") h.callService("media_player", "media_pause", { entity_id: pause });
  },
  photos(body) {
    const p = document.createElement("nina-photos-card");
    const pc = Object.assign({ title: "Gallery", height: "100%" }, this.cfg("photos"));
    if (this.opts?.album) { pc.album = this.opts.album; delete pc.scenes; } // an album asked for by name
    pc.add = false; // its Add photos is this view's, after the controls
    p.setConfig(pc);
    body.appendChild(p);
    const h = this.hass();
    if (h) p.hass = h;
    this.pics = p; this.playing = true;
    p.onMode = (m) => { this.playing = m === "show"; this.mark(); }; // its machine moves the ⏸ ▶
  },
  volume() { // the slider's level
    this.audio(); // at nothing: not heard
    if (!this.cmd || this.what !== "videos") return;
    if (this.muted) { this.cmd("mute"); return; }
    this.cmd("unMute");
    this.cmd("setVolume", [Math.round(this.vol)]);
  },
  mark() {
    this.audio();
    const r = this.root; if (!r) return;
    r.querySelector('[data-f="play"]').textContent = this.playing ? "⏸" : "▶";
    const m = r.querySelector('[data-f="mute"]'); if (m) m.textContent = this.muted ? "🔇" : "🔊";
  },
  act(f) {
    if (f === "close") return this.close();
    if (f === "full") { // the whole screen: the browser's full screen where it may (her shell's frame allows it), else the page's
      this.full = !this.full;
      const pip = this.root.querySelector(".pip"), b = this.root.querySelector('[data-f="full"]');
      pip.classList.toggle("full", this.full); b.title = this.full ? "Back to the card" : "Full screen";
      if (this.full && pip.requestFullscreen && !document.fullscreenElement) pip.requestFullscreen().catch(() => {});
      if (!this.full && document.fullscreenElement) document.exitFullscreen().catch(() => {});
      this.place(this.rect(this.big));
      return;
    }
    if (f === "add") { this.pics?.openAdd?.(); return; } // Add photos: the album field over the photos, then the picker's QR
    if (f === "size") { if (this.full) this.act("full"); this.big = !this.big; this.root.querySelector(".pip").classList.toggle("small", !this.big); this.place(this.rect(this.big)); return; }
    if (f === "prev" || f === "next" || f === "play") this.keeper().touched(this.el); // the person's: not the hush's any more
    if (this.what === "videos") {
      if (f === "prev") this.cmd("previousVideo");
      else if (f === "next") this.cmd("nextVideo");
      else if (f === "play") this.cmd(this.playing ? "pauseVideo" : "playVideo");
      else if (f === "mute") { this.muted = !this.muted; this.volume(); this.mark(); }
    } else {
      if (f === "prev") this.pics.fsm("back");
      else if (f === "next") this.pics.fsm("next");
      else if (f === "play") this.pics.fsm("play");
    }
  },
  // close: back into its card (where one is docked), or faded; now: at once (another opens)
  close(now) {
    if (!this.el) return;
    this.stopHello?.();
    if (this.onMsg) window.removeEventListener("message", this.onMsg);
    removeEventListener("resize", this.onResize);
    document.removeEventListener("fullscreenchange", this.onFs);
    document.removeEventListener("keydown", this.onKey);
    if (this.full) { this.full = false; if (document.fullscreenElement) document.exitFullscreen().catch(() => {}); }
    const el = this.el, what = this.what, pip = this.root?.querySelector(".pip"), card = this.docked(what);
    this.el = this.root = this.cmd = this.onMsg = this.pics = this.stopHello = null;
    this.what = null;
    this.audio(); // closed: not heard any more
    if (now || !pip) { el.remove(); this.cards[what]?.away(false); return; }
    if (card) {
      const r = card.getBoundingClientRect();
      pip.classList.add("docked");
      for (const k of ["left", "top", "width", "height"]) pip.style[k] = r[k] + "px";
      setTimeout(() => { el.remove(); card.away(false); }, 460);
    } else { pip.style.opacity = 0; setTimeout(() => el.remove(), 320); }
  },
};

addEventListener("pagehide", () => Stage.audio(true)); // the page left (a reload, the kiosk's next page): not heard

class NinaStageCard extends HTMLElement {
  setConfig(c) {
    this.c = c || {};
    Stage.conf = this.c;
    Stage.listen(panelOf(this.c));
    if (this.root) return;
    this.root = mount(this, `<style>
      ha-card { padding: 6px 10px; display: flex; gap: 8px; align-items: center; }
      button { flex: 1; height: 38px; border-radius: 999px; background: rgba(255,255,255,.09); font-size: 15px; }
    </style><ha-card>
      ${this.c.videos ? `<button data-w="videos" title="Videos, large on the screen">▶ Videos</button>` : ""}
      ${this.c.photos ? `<button data-w="photos" title="The gallery, large on the screen">🖼 Photos</button>` : ""}</ha-card>`);
    this.root.querySelectorAll("button").forEach((b) => b.addEventListener("click", () => Stage.open(b.dataset.w)));
  }
  set hass(h) { if (Stage.pics && !Stage.pics._hass) Stage.pics.hass = h; }
  getCardSize() { return 1; }
}

// The dynamic cards (the user, 2026-11-26): Videos and Photos as cards of her column, like the
// others; asked for (her tool "screen", or a tap) the card leaves the panel and grows into the picture
// in picture with its controls, its place kept; closed, it flies back into it.
//
//   type: custom:nina-media-card
//   show: videos | photos
//   videos: {playlist: PLSh0S6uPqqgA}       # show: videos
//   photos: {album: "Nina's gallery"} | {scenes: true}   # show: photos (Google Photos, or her scenes)
//   pause: media_player.music_player_daemon # paused when a video starts (optional)
//   title, icon, scene (the background where there is no picture yet), height (default 108px)
class NinaMediaCard extends HTMLElement {
  setConfig(c) {
    const v = c?.show === "photos";
    this.c = Object.assign({ show: "videos", title: v ? "Photos" : "Videos", icon: v ? "mdi:image-multiple" : "mdi:youtube",
      scene: v ? "fortune" : "music", height: "108px" }, c || {});
    const w = this.c.show;
    Stage.cards[w] = this;
    Stage.confs[w] = this.c[w];
    if (this.c.pause) Stage.confs[w + ":pause"] = this.c.pause;
    Stage.listen(panelOf(this.c));
    if (this.root) return;
    this.root = mount(this, `<style>
      ha-card { height: var(--h); padding: 12px 14px; cursor: pointer; transition: opacity .3s ease; }
      .bg img { opacity: 1; transform: none; transition: opacity 1.2s ease; }
      .bg img.off { opacity: 0; }
      .go { position: absolute; right: 12px; bottom: 12px; width: 40px; height: 40px; padding: 0; border-radius: 50%; font-size: 17px; }
      .gone { position: absolute; inset: 0; display: none; place-items: center; border: 2px dashed rgba(255,255,255,.35);
              border-radius: inherit; color: rgba(255,255,255,.8); font-size: .9em; background: rgba(10,8,7,.55); }
      ha-card.away .gone { display: grid; } ha-card.away .body, ha-card.away .go { visibility: hidden; }
    </style><ha-card><div class="bg"><img alt=""><img class="off" alt=""></div>
      <div class="body"><div class="head"><div class="icon"><ha-icon icon="${this.c.icon}"></ha-icon></div>
        <div><div class="title">${this.c.title}</div><div class="sub"></div></div></div></div>
      <button class="go" title="Large on the screen">${w === "photos" ? '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 4h6v6M10 20H4v-6M20 4l-7 7M4 20l7-7"/></svg>' : "▶"}</button>
      <div class="gone">on the screen ↗</div></ha-card>`);
    const card = this.root.querySelector("ha-card");
    card.style.setProperty("--h", this.c.height);
    card.addEventListener("click", () => Stage.open(w));
    { const sub = this.root.querySelector(".sub"); if (w === "photos") sub.textContent = this.c.photos?.album || "her scenes"; else follow(sub, (n) => { sub.textContent = `ask ${n}, or tap`; }); }
    this.thumb();
  }
  // the background: the last video's still (videos), the gallery turning slowly (photos), or the scene
  async thumb() {
    const imgs = this.root.querySelectorAll(".bg img");
    const show = (url) => { const [a, b] = imgs; const on = a.classList.contains("off") ? a : b, off = on === a ? b : a;
      on.onload = () => { on.classList.remove("off"); off.classList.add("off"); }; on.src = url; };
    if (this.c.show === "videos") {
      const id = localStorage.getItem("nina-last-video");
      show(id ? `https://i.ytimg.com/vi/${id}/hqdefault.jpg` : `${ASSETS}scenes/${this.c.scene}/1.webp`);
      return;
    }
    clearInterval(this.turn);
    const sc = await fetch(`${ASSETS}scenes/scenes.json`).then((r) => r.json()).catch(() => ({ frames: {} }));
    const urls = Object.entries(sc.frames || {}).flatMap(([k, n]) => Array.from({ length: n }, (_, i) => `${ASSETS}scenes/${k}/${i + 1}.webp`));
    if (!urls.length) return;
    let i = Math.floor(Math.random() * urls.length);
    show(urls[i]);
    this.turn = setInterval(() => this.isConnected && show(urls[(i = (i + 1) % urls.length)]), 9000);
  }
  away(on) { this.root?.querySelector("ha-card").classList.toggle("away", on); }
  connectedCallback() { if (Stage.what === this.c?.show) this.away(true); if (this.root && !this.turn && this.c.show === "photos") this.thumb(); }
  disconnectedCallback() { clearInterval(this.turn); this.turn = null; }
  set hass(h) { if (Stage.pics && !Stage.pics._hass) Stage.pics.hass = h; }
  getCardSize() { return 2; }
}


// The office group on her screen (WhatsApp, nina-live whatsapp/; the user, 2026-11-26): read only. Its
// last messages, newest at the bottom; a tap opens it large. Her panel's "whatsapp" fact (the shown
// groups' recent messages) and its live "whatsapp" events.
//
//   type: custom:nina-chat-card
//   chat: Office          # the group's name; none: the first of her settings' WhatsApp groups
//   lines: 4              # messages in the card (default 4)
class NinaChatCard extends HTMLElement {
  setConfig(c) {
    // chat "": the first group of her settings; all: every chat she shows (her Communication page); copy: each message
    // selectable and with a Copy (the user, 2026-11-29: send yourself a token, copy it on the tablet)
    this.c = Object.assign({ chat: "", title: "", icon: "mdi:whatsapp", lines: 4, scene: "agenda", height: "", all: false, copy: false }, c || {});
    this.panel = panelOf(this.c);
    if (this.root) return;
    this.root = mount(this, `<style>
      ha-card { cursor: pointer; padding: 12px 14px; }
      .bg img { opacity: .55; transform: none; }
      .msgs { display: flex; flex-direction: column; gap: 5px; }
      .m { font-size: .9em; line-height: 1.3; } .m b { font-weight: 600; } .m .t { color: rgba(255,255,255,.55); font-size: .8em; margin-left: 6px; }
      .m.me b { color: #f0a37f; } .m.to b::after { content: " → " var(--nina-who, "Nina"); font-weight: 400; color: rgba(255,255,255,.55); }
      .empty { color: rgba(255,255,255,.65); font-size: .9em; }
      .msgs { user-select: text; -webkit-user-select: text; }
      :host([chat]) .msgs { display: flex; flex-direction: column; gap: 6px; } /* no scroll of its own: the panel it sits in scrolls (two scroll bars on the Pixel, 2026-12-09); its last lines shown, the whole chat on a tap */
      :host([chat]) .box { display: flex; flex-direction: column; gap: 6px; }
      :host([chat]) .msgs > .box:nth-child(2) { margin-top: auto; } /* the chat's name on top, its messages filling up from the bottom (justify-content would cut the top off once it scrolls) */
      :host([chat]) .m { max-width: 82%; align-self: flex-start; background: rgba(255,255,255,.08); border-radius: 12px 12px 12px 4px; padding: 6px 10px; overflow-wrap: anywhere; }
      :host([chat]) .m.me { align-self: flex-end; background: rgba(217,119,87,.25); border-radius: 12px 12px 4px 12px; }
      :host([chat]) .m b { display: block; font-size: .8em; opacity: .85; margin-bottom: 1px; }
      :host([chat]) .m .t { display: block; text-align: right; margin: 2px 0 0; }
      :host([chat]) .day { align-self: center; font-size: .75em; opacity: .55; margin: 6px 0 2px; } .chat { font-size: .78em; letter-spacing: .06em; text-transform: uppercase; opacity: .6; margin: 10px 0 2px; font-weight: 600; }
      .m .g { font-weight: 400; opacity: .7; } .m.me .g { color: #f3eee8; }
      .sw { display: none; margin-left: auto; align-items: center; gap: 6px; font-size: .85em; cursor: pointer; user-select: none; }
      .sw.on { display: flex; }
      .m .cp { margin-left: 8px; border: 0; border-radius: 999px; padding: 2px 9px; font: inherit; font-size: .78em; cursor: pointer;
               background: rgba(255,255,255,.12); color: #f3eee8; } .m .cp.ok { background: #6aa84f; }
    </style><ha-card><div class="bg"><img alt="" src="${ASSETS}scenes/${this.c.scene}/1.webp"></div><div class="body">
      <div class="head"><div class="icon"><ha-icon icon="${this.c.icon}"></ha-icon></div>
        <div><div class="title">${this.c.title || this.c.chat}</div><div class="sub">WhatsApp</div></div>
        <label class="sw"><input type="checkbox"><span class="swl">Nina answering</span></label></div>
      <div class="content"><div class="msgs"><div class="empty">…</div></div></div></div></ha-card>`);
    if (this.c.height) this.root.querySelector("ha-card").style.minHeight = this.c.height;
    ui.headButtons(this.root.querySelector(".head"), this.c.buttons); // its facilities: People, Mail outside (nina-live docs/design/google-panels.md)
    if (!this.c.copy) this.root.querySelector("ha-card").addEventListener("click", () => this.open()); // a copying page stays as it is
    this.root.querySelector(".msgs").addEventListener("click", (e) => { const b = e.target.closest?.(".cp"); if (b) { e.stopPropagation(); this.copyOut(b); } });
    // her answering switch (the maintainer, 2026-12-09): on, she answers direct messages and, in her groups, what names
    // her (on the person's own number as their secretary; on her own, active in its chats); off, only the person's own chat
    const sw = this.root.querySelector(".sw");
    sw.addEventListener("click", (e) => e.stopPropagation());
    sw.querySelector("input").addEventListener("change", (e) => {
      const on = e.target.checked; this.answering(on);
      P.act("chat_set", JSON.stringify({ channel: this.channel || "whatsapp", answering: on })).catch(() => this.answering(!on));
    });
  }
  // answering: her switch as her channel layer says (undefined: a channel without one, the old process: hidden)
  answering(on) {
    const sw = this.root.querySelector(".sw");
    sw.classList.toggle("on", on !== undefined && this.c.all);
    if (on === undefined) return;
    sw.querySelector("input").checked = !!on;
    sw.querySelector(".swl").textContent = `${who()} ${on ? "answering" : "not answering"}`;
  }
  status(state) { if (state) this.root.querySelector(".sub").textContent = `WhatsApp · ${String(state).replace("_", " ")}`; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    port(this.panel).state().then((s) => { this.take(s.facts?.whatsapp); const w = s.facts?.settings?.whatsapp; if (w) this.status(w.state || (w.connected ? "connected" : "")); }).catch(() => this.say("her panel is not reachable"));
    stageStream(this.panel).addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev === "whatsapp") this.take(e);
      else if (e.ev === "wa_status" || e.ev === "whatsapp_state") this.status(e.state);
      else if (e.ev === "plugin" && e.event === "chat_state" && e.channel === (this.channel || "whatsapp")) this.answering(e.answering);
    });
  }
  say(t) { this.root.querySelector(".msgs").innerHTML = `<div class="empty">${t}</div>`; }
  take(f) {
    if (!f) return this.say("WhatsApp is not linked yet");
    const chats = f.chats || [];
    if (this.c.all) { // every group she shows, their messages mixed in time, each with its group's name
      this.root.querySelector(".title").textContent = this.c.title || "Communication";
      if (f.channel) this.channel = f.channel;
      this.answering(f.answering);
      const el = this.root.querySelector(".msgs");
      if (!chats.length) return this.say("no group shown yet: tick one in the Communication card (her settings)");
      this.setAttribute("chat", ""); // a chat: bubbles, the newest at the bottom
      const all = [];
      for (const ch of chats) for (const m of ch.messages || []) all.push({ ...m, group: ch.name || "a chat" });
      all.sort((a, b) => a.at - b.at);
      this.render(el, all.slice(-this.c.lines));
      const sc = this.root.querySelector(".content"), end = () => { sc.scrollTop = sc.scrollHeight; }; // its content scrolls when its page gives it a height
      end(); requestAnimationFrame(end); // again once laid out (a card drawn hidden has no height yet)
      if (!this.ends) { this.ends = new ResizeObserver(end); this.ends.observe(sc); } // and when its page shows it, or the window changes
      return;
    }
    const chat = this.c.chat ? chats.find((c) => (c.name || "").toLowerCase() === this.c.chat.toLowerCase()) : chats[0];
    const name = this.c.chat || chat?.name || "";
    this.root.querySelector(".title").textContent = this.c.title || name || "WhatsApp";
    this.msgs = chat?.messages || [];
    if (!chat?.chat) return this.say(name ? `not in a group named “${name}”` : "no group chosen (her settings: the WhatsApp card's groups)");
    this.render(this.root.querySelector(".msgs"), this.msgs.slice(-this.c.lines));
    this.big?.(this.msgs);
  }
  render(el, msgs) {
    const esc = (t) => String(t || "").replace(/[&<>]/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[ch]);
    if (!msgs.length) { el.innerHTML = `<div class="empty">nothing written yet</div>`; return; }
    let day = ""; const copy = this.c.copy;
    el.innerHTML = msgs.map((m) => {
      const d = new Date(m.at), today = new Date().toDateString() === d.toDateString();
      // its date and time: the time alone today; a day's name and date before (a line for each new day in a chat)
      const t = (today ? "" : d.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" }) + " ") + d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
      const dk = d.toDateString(), sep = this.c.all && dk !== day ? `<div class="day">${today ? "today" : d.toLocaleDateString([], { weekday: "long", day: "numeric", month: "long" })}</div>` : "";
      day = dk;
      return sep + render1(m, t);
    }).join("");
    return;
    function render1(m, t) {
      const body = m.text ? esc(m.text) : `<i>[${esc(m.kind)}]</i>`;
      const cp = copy && m.text ? `<button class="cp" data-text="${esc(m.text).replace(/"/g, "&quot;")}">Copy</button>` : "";
      const g = m.group ? ` <span class="g">· ${esc(m.group)}</span>` : ""; // the mixed groups: which one it came in
      return `<div class="m${m.me ? " me" : ""}${m.to_her ? " to" : ""}"><b>${esc(m.me ? m.from || who() : m.from || "someone")}${g}</b> ${body}<span class="t">${t}</span>${cp}</div>`;
    }
  }
  // copyOut: a message's text to the clipboard (the async API where the page may; else a selected textarea)
  async copyOut(b) {
    const text = b.dataset.text.replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
    let ok = false;
    try { await navigator.clipboard.writeText(text); ok = true; } catch { /* an older WebView */ }
    if (!ok) {
      const ta = document.createElement("textarea"); ta.value = text; ta.style.cssText = "position:fixed;opacity:0";
      document.body.append(ta); ta.select(); try { ok = document.execCommand("copy"); } catch { /* none */ } ta.remove();
    }
    b.textContent = ok ? "Copied" : "Select it"; b.classList.toggle("ok", ok);
    setTimeout(() => { b.textContent = "Copy"; b.classList.remove("ok"); }, 2500);
  }
  // large: all its recent messages, kept up to date while open
  async open() {
    const el = document.createElement("div");
    el.innerHTML = `<style>.wrap { background: #14100e; color: #fff; padding: 16px 18px; font: 15px system-ui, sans-serif; }
      .h { font-weight: 600; font-size: 1.15em; margin-bottom: 10px; } .msgs { display: flex; flex-direction: column; gap: 8px; max-height: 70vh; overflow-y: auto; overflow-x: hidden; } .m { overflow-wrap: anywhere; }
      .m { line-height: 1.35; } .m b { font-weight: 600; } .m .t { color: rgba(255,255,255,.5); font-size: .8em; margin-left: 6px; }
      .m.me b { color: #f0a37f; } .m.to b::after { content: " → " var(--nina-who, "Nina"); font-weight: 400; color: rgba(255,255,255,.5); } .empty { color: rgba(255,255,255,.6); }</style>
      <div class="wrap"><div class="h">${this.root.querySelector(".title").textContent} · WhatsApp</div><div class="msgs"></div></div>`;
    const box = el.querySelector(".msgs");
    this.big = (msgs) => { this.render(box, msgs || []); box.scrollTop = box.scrollHeight; };
    this.big(this.msgs);
    const close = await ui.expand(el);
    const was = close;
    this.closeBig = () => { this.big = null; was?.(); };
  }
  set hass(h) {}
  getCardSize() { return 3; }
}

// ---- activity ---------------------------------------------------------------------------------
const TOOL_WORDS = { home_timers: "a timer", home_music: "the music", home_glow: "the bedroom light", home_lights: "the lights",
  home_air: "the air", home_comfort: "the air", home_agenda: "the agenda", calendar: "the calendar", lists: "the lists",
  weather: "the weather", web_search: "the web", narrate: "herself", home_persona: "her mood", home_habits: "a habit",
  home_scenes: "a scene", delegate: "a task", screen: "the screen" };
class NinaActivityCard extends NinaBase {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame(this.c.scene || "habits", 2, "mdi:timeline-clock", `What ${who()} did`, "her tools, her moods, who came by");
    { const t = this.root.querySelector(".title"); if (t) follow(t, (n) => { t.textContent = `What ${n} did`; }); }
    el.innerHTML = `<div class="list"></div>`;
    if (this.c.list_height) this.root.querySelector("ha-card").style.setProperty("--list-height", this.c.list_height);
    const render = (items) => {
      const list = this.root.querySelector(".list");
      let lastArt = "";
      const rows = [];
      for (const e of items) {
        const t = new Date(e.at * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
        let what = null;
        if (e.ev === "tool") what = [`${TOOL_WORDS[e.name] || e.name.replace(/^home_/, "")}`, e.result?.text || ""];
        else if (e.ev === "persona") { if (e.artwork !== lastArt) { what = [`her mood: ${e.mood}`, `as ${e.artwork}${e.override ? ", held" : ""}${e.moon ? ", " + e.moon : ""}`]; lastArt = e.artwork; } }
        else if (e.ev === "presence") what = [e.kind === "left" ? "nobody at the screen" : e.kind === "near" ? "someone at the screen" : "someone in the room", e.distance ? `${(+e.distance).toFixed(1)} m` : ""];
        else if (e.ev === "surprises" && e.unseen) what = ["a surprise", `${e.unseen} new, ${e.open} open`];
        if (what) rows.push(`<div class="item"><div class="when">${t}</div><div class="what"><b>${what[0]}</b><div>${what[1]}</div></div></div>`);
      }
      list.innerHTML = rows.reverse().slice(0, this.c.max || 30).join("") || `<div class="empty">Nothing yet.</div>`;
    };
    const scenes = fetch(`${ASSETS}scenes/scenes.json`).then((r) => r.json()).catch(() => null);
    const sceneOf = async (items) => { // the background: the scene of the newest thing she did (not follow: that is
      // nina-who.js's, named in this function's title above; a local follow hid it, "Cannot access 'follow' before
      // initialization", and the card drew nothing, 2026-12-18)
      const sc = await scenes;
      if (!sc) return;
      for (const e of [...items].reverse()) {
        const name = e.ev === "tool" ? sc.tools[e.name] : e.ev === "surprises" && e.unseen ? "surprise" : e.ev === "persona" ? "fortune" : null;
        if (name) return this.scene(name, sc.frames[name]);
      }
    };
    const load = () => P.recent().then((items) => { render(items); sceneOf(items); }).catch(() => (this.root.querySelector(".list").innerHTML = `<div class="empty">Her panel is not reachable.</div>`));
    load();
    this.timer = setInterval(load, 15000);
  }
}

// ---- surprises --------------------------------------------------------------------------------
class NinaSurprisesCard extends NinaBase {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("surprise", 1, "mdi:flag", "Surprises", "where her rules did not expect what happened");
    el.innerHTML = `<div class="list"></div><div class="row tell"><button class="ask">Tell me about them</button><span class="note">She says it aloud.</span></div>`;
    if (this.c.list_height) this.root.querySelector("ha-card").style.setProperty("--list-height", this.c.list_height);
    this.root.querySelector(".ask").addEventListener("click", () => P.act("type", "What surprised you?").catch(() => {}));
    // her Surprises page as her panel makes it (nina-live explain/page.go; the user, 2026-12-19): one sentence each,
    // the same moment once with a count, only her world's, a week at most; a tap on one closes it (surprises_seen).
    const esc = (t) => String(t ?? "").replace(/[&<>"]/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[ch]);
    const list = this.root.querySelector(".list");
    const render = (entries) => {
      list.innerHTML = entries.map((s, i) => {
        const t = new Date(s.ts).toLocaleString([], { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
        const n = s.count > 1 ? ` <span class="note">×${s.count}</span>` : "";
        return `<div class="item" data-i="${i}" title="Tap when seen: it leaves the list"><div class="when">${t}</div><div class="what"><b>${esc(s.member)}</b>${n}<div>${esc(s.words)}</div></div></div>`;
      }).join("") || `<div class="empty">Nothing has surprised her this week.</div>`;
      this.root.querySelector(".row.tell").style.display = entries.length ? "" : "none"; // nothing to tell (revisor, 2026-12-19)
      list.querySelectorAll(".item").forEach((el) => el.addEventListener("click", () =>
        P.act("surprises_seen", JSON.stringify({ ids: entries[+el.dataset.i].ids })).catch(() => {})));
    };
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "surprises_page") render(e.entries || []); });
    const load = () => P.act("surprises_read", "").catch(() => (list.innerHTML = `<div class="empty">Her panel is not reachable.</div>`));
    load();
    this.timer = setInterval(load, 30000);
  }
}

// ---- WhatsApp: her linked device and the groups on her screen (2026-11-26) — RETIRED ----------
// Retired (the maintainer, 2026-12-09: "plugins should be the same on host and on the Android, so the
// cards should be the same"): her WhatsApp settings card is the communication plugin's own
// (nina-communication-card, its web/communication-card.js, 0.3.0 on), on a desktop and on Nina Pocket
// alike, with everything this one had (the link, unlink, the groups on her screen, Save, "Read her
// groups again"). This one stays only for a communication plugin before 0.3.0 (the process plugin),
// whose cards.json names it on her Settings (side.html mounts a plugin's settings cards as they come);
// her own pages never show it. Its element stays defined besides: plugins' modules wait for it
// (customElements.whenDefined) before they use window.Nina. Remove it once no 0.2.x plugin is left.
// Linked or not, connected, the number; Link a device (a QR from her panel, scanned on the phone:
// Linked devices → Link a device), Unlink (asked twice); the groups she is in, ticked for her screen
// (the first ticked: the WhatsApp card's); how she answers is her config's (whatsapp.answer), shown
// only: on a person's own number she must never start answering their contacts from a screen.
class NinaWhatsAppCard extends NinaBase {
  get css() { // the shadow root's own rules (a getter: HTMLElement.style is the host's inline style)
    return `
      .st { font-size: .95em; margin: 4px 0 8px; } .st b { font-weight: 600; }
      .qr { display: none; text-align: center; margin: 8px 0; } .qr img { width: 240px; height: 240px; background: #fff; padding: 10px; border-radius: 12px; }
      .groups { max-height: var(--gh, 220px); overflow: auto; background: rgba(0,0,0,.35); border-radius: 10px; padding: 6px 10px; }
      .g { display: flex; align-items: center; justify-content: flex-start; gap: 8px; padding: 3px 0; font-size: .92em; cursor: pointer; width: auto; color: #fff; }
      .g span { flex: 1; text-align: left; }
      .filter { width: 100%; box-sizing: border-box; margin-bottom: 6px; }
      .danger { background: #a3402a; }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    // its title from the config: the communication plugin shows it as its card, "Communication"
    const el = this.frame("info", 1, "mdi:whatsapp", // its own scene, not Her models' (the user, 2026-12-05)
      this.c?.title || "WhatsApp", this.c?.subtitle || "her linked device and the groups on her screen");
    el.innerHTML = `
      <div class="st">…</div>
      <div class="row acts"><button class="link">Link a device</button><button class="ghost unlink">Unlink</button><button class="danger sure" style="display:none">Unlink: sure?</button><span class="note msg"></span></div>
      <div class="qr"><img alt="QR code to scan"><div class="note qrn"></div></div>
      <div class="gsec">
        <div class="row"><label>On her screen</label><input class="filter" placeholder="find a group"></div>
        <div class="groups"></div>
        <div class="row"><button class="save">Save</button><button class="ghost refresh">Read her groups again</button><span class="note gmsg"></span></div>
        <div class="note">Ticked groups appear on her WhatsApp card (the first ticked is the card's) and are kept. How she answers is set in her config: <span class="mode"></span>.</div>
      </div>`;
    if (this.c.expanded) this.root.querySelector(".groups").style.setProperty("--gh", this.c.list_height || "50vh");
    const q = (x) => this.root.querySelector(x);
    q(".link").addEventListener("click", () => this.act("whatsapp_link", "waiting for the code…"));
    q(".unlink").addEventListener("click", () => { q(".sure").style.display = ""; setTimeout(() => (q(".sure").style.display = "none"), 6000); });
    q(".sure").addEventListener("click", () => { q(".sure").style.display = "none"; this.act("whatsapp_unlink", "unlinking…"); });
    q(".refresh").addEventListener("click", () => this.act("whatsapp_refresh", "reading…", ".gmsg"));
    q(".filter").addEventListener("input", () => this.list());
    q(".save").addEventListener("click", async () => {
      const r = await P.act("whatsapp_show", this.ticked().join(", "));
      q(".gmsg").textContent = r.error ? "not saved: " + r.error : "saved";
      setTimeout(() => (q(".gmsg").textContent = ""), 3000);
    });
  }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    P.state().then((s) => this.take(s.facts?.settings)).catch(() => (this.root.querySelector(".st").textContent = "her panel is not reachable"));
    stageStream(PANEL).addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev === "settings") this.take(e);
      else if (e.ev === "wa_status") this.status(e);
    });
  }
  async act(action, wait, where = ".msg") {
    const q = (x) => this.root.querySelector(x);
    q(where).textContent = wait;
    const r = await P.act(action);
    q(where).textContent = r.error ? r.error : "";
  }
  take(st) {
    if (!st) return;
    const w = st.whatsapp, q = (x) => this.root.querySelector(x);
    if (!w) { q(".st").textContent = "WhatsApp is not enabled in her config (whatsapp.enabled)"; q(".acts").style.display = q(".gsec").style.display = "none"; return; }
    this.w = w;
    if (!this.chosen || !this.dirty) this.chosen = (st.whatsapp_show || w.show || []).slice();
    const linked = w.linked ? `linked${w.name ? " as <b></b>" : ""}${w.number ? ` · number ending ${String(w.number).slice(-4)}` : ""} · ${w.connected ? "connected" : "not connected"}` : "not linked";
    q(".st").innerHTML = linked; if (w.name) q(".st b").textContent = w.name;
    q(".link").style.display = w.linked ? "none" : ""; q(".unlink").style.display = w.linked ? "" : "none";
    q(".gsec").style.display = w.linked ? "" : "none";
    q(".mode").textContent = { named: "named (direct messages, and groups that name her)", self: "self (only the number's own \"Message yourself\" chat)", none: "none (reads only)" }[w.answer] || w.answer;
    if (w.linked) q(".qr").style.display = "none";
    this.list();
  }
  status(e) {
    const q = (x) => this.root.querySelector(x);
    if (e.state === "qr" && e.png) {
      q(".qr").style.display = "block"; q(".qr img").src = e.png; // block: its rule hides it
      q(".qrn").textContent = `On the phone: WhatsApp → Settings → Linked devices → Link a device, and scan (code ${e.n}; a new one every ~20 s).`;
      q(".msg").textContent = "";
    } else if (e.state === "linked") { q(".qr").style.display = "none"; q(".msg").textContent = "linked"; }
    else if (e.state === "link_ended") { q(".qr").style.display = "none"; q(".msg").textContent = "not linked (" + (e.reason || "ended") + "): try again"; }
    else if (e.state === "logged_out") { q(".msg").textContent = "unlinked"; }
  }
  ticked() { return this.chosen || []; }
  list() {
    const box = this.root.querySelector(".groups"), f = this.root.querySelector(".filter").value.toLowerCase();
    const all = [...new Set([...(this.chosen || []), ...(this.w?.groups || [])])];
    box.replaceChildren();
    if (!all.length) { box.textContent = "in no group yet: add her number to one, then read her groups again"; return; }
    for (const name of all) {
      if (f && !name.toLowerCase().includes(f)) continue;
      const lab = document.createElement("label"); lab.className = "g";
      const cb = document.createElement("input"); cb.type = "checkbox"; cb.checked = this.chosen.includes(name);
      cb.addEventListener("change", () => {
        this.dirty = true;
        this.chosen = cb.checked ? [...this.chosen, name] : this.chosen.filter((x) => x !== name);
      });
      const t = document.createElement("span"); t.textContent = name + (this.chosen[0] === name ? "  (her card's)" : "");
      lab.append(cb, t); box.appendChild(lab);
    }
  }
}

// ---- her guided setup: her keys, her Google account, her channels, one integration at a time (2026-11-28) ----
// The user: no coding agent drives the person's browser, so she guides them. "Add" starts an integration's
// steps: each step's page opens in one tab of its own ("nina-setup", the same tab for every step), she says
// what to do there word for word (the narration goes on while the person is in that tab), the step's check
// proves it before Next; no step is skipped (Back, Check, Next; a guide not wanted is closed). A key is pasted here, checked, then kept
// (chmod 600, the old one beside it); nothing secret comes back to this page (nina-live setup/).
// signinActions: what a setup step shows of its Sign in and its Next (the user, 2026-12-17: signed in, the same
// "Sign in with Google" was still there beside Next, so it was pressed again). The sign-in step: before it, its button
// alone; signed in, the tick and Next alone, in her colour (go). Any other step: Next as always.
function signinActions(c, r) {
  const on = c?.input === "signin", signed = on && !!r?.ok;
  return { signin: on && !signed, next: !on || signed, go: signed };
}

class NinaSetupCard extends NinaBase {
  get css() {
    return `
      .ints .item { align-items: center; } .ints .what { cursor: default; }
      .ints .projects { margin: 2px 0 10px; font-size: .92em; opacity: .9; }
      .ints .projects .pj { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 6px; }
      .ints .projects .pj button { padding: 4px 12px; min-height: 0; }
      .pill.ok { background: #5d8a5b; } .pill.bad { background: #a3402a; } .pill.opt { background: rgba(255,255,255,.12); }
      .guide { display: none; background: rgba(0,0,0,.42); border-radius: 12px; padding: 10px 12px; margin: 8px 0; }
      .guide .gt { font-weight: 600; font-size: 1.05em; } .guide .stt { font-weight: 600; margin: 8px 0 2px; }
      .guide .txt { font-size: .95em; } .guide details { margin: 6px 0; font-size: .88em; color: rgba(255,255,255,.85); }
      .guide textarea { width: 100%; box-sizing: border-box; min-height: 90px; font: .85em monospace; color: #fff;
                        background: rgba(0,0,0,.4); border: 1px solid rgba(255,255,255,.25); border-radius: 10px; padding: 7px 10px; }
      .res { margin: 6px 0; font-size: .92em; } .res.ok { color: #9fd49a; } .res.bad { color: #f2a08c; }
      .res .hint { color: rgba(255,255,255,.85); margin-top: 3px; }
      .res button.go { margin-top: 8px; background: #d97757; } /* the way on (a page where the person fixes it) */
      button.next.go { background: #d97757; color: #fff; } /* signed in: Next, the one thing to press */
      .qr { display: none; text-align: center; margin: 8px 0; } .qr img { width: 220px; height: 220px; background: #fff; padding: 10px; border-radius: 12px; }
      .acts { flex-wrap: wrap; } .foot { flex-wrap: wrap; } .foot label { width: auto; display: flex; gap: 6px; align-items: center; }
      .svcs .g { display: flex; align-items: center; gap: 8px; padding: 4px 0; font-size: .92em; cursor: pointer; }
      .svcs input:disabled + span { color: rgba(255,255,255,.5); }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    // only: the steps a plugin's own card shows (Google's card: ["google"]), titled as the plugin; skip: the steps other
    // cards show (her own Setup card leaves out what a plugin's card has)
    const el = this.frame("agenda", 2, this.c.icon || "mdi:key-chain", this.c.title || "Her setup", this.c.subtitle || "her keys and what she is given");
    if (this.c.list_height) this.root.querySelector("ha-card").style.setProperty("--list-height", this.c.list_height);
    el.innerHTML = `
      <div class="guide">
        <div><span class="gt"></span><span class="pill gs"></span></div>
        <div class="stt"></div><div class="txt"></div>
        <details><summary>What Nina says</summary><div class="say"></div></details>
        <div class="row acts"><button class="ghost open">Open the page ↗</button><button class="ghost again">Say it again</button></div>
        <div class="in secret"><div class="row"><input class="key" type="password" autocomplete="off" spellcheck="false" placeholder="paste the key here"><button class="give">Check and keep</button></div></div>
        <div class="in text"><div class="row"><input class="val" type="text" autocomplete="off" spellcheck="false"><button class="giveVal">Check and keep</button></div></div>
        <div class="in services"><div class="svcs"></div></div>
        <div class="in client">
          <div class="row"><label>Client ID</label><input class="cid" autocomplete="off" spellcheck="false" placeholder="…apps.googleusercontent.com"></div>
          <div class="row"><label>Client secret</label><input class="csec" type="password" autocomplete="off" spellcheck="false"></div>
          <div class="row"><button class="giveIds">Check and keep</button></div>
          <details><summary>Or one made before, or its JSON</summary>
            <div class="row"><label>One made before</label><select class="found"></select><button class="ghost pick">Use it</button></div>
            <textarea class="json" spellcheck="false" placeholder="paste the downloaded JSON here"></textarea><div class="row"><button class="giveJson">Check and keep</button></div>
          </details></div>
        <div class="in signin"><div class="row"><button class="signin">Sign in with Google ↗</button></div></div>
        <div class="in whatsapp"><div class="row"><button class="link">Show the code</button></div><div class="qr"><img alt="QR code to scan"></div></div>
        <div class="res"></div>
        <div class="row acts"><button class="ghost back">Back</button><button class="ghost check">Check</button>
          <button class="short"></button><button class="next">Next</button><button class="ghost close">Close</button></div>
      </div>
      <div class="list ints"></div>
      <div class="row foot"><label><input type="checkbox" class="narrate"> Nina says each step</label>
        <button class="ghost refresh">Check all again</button><span class="note msg"></span></div>`;
    const q = (x) => this.root.querySelector(x);
    const go = (a, arg, page) => { if (page) this.open(page); return this.act(a, arg); };
    q(".open").addEventListener("click", () => this.open(this.cur?.url));
    q(".again").addEventListener("click", () => this.act("setup_say"));
    q(".give").addEventListener("click", () => { const v = q(".key").value; q(".key").value = ""; if (v.trim()) this.act("setup_value", v); });
    q(".key").addEventListener("keydown", (e) => { if (e.key === "Enter") q(".give").click(); });
    // a value typed (her place for the weather): kept in the field, it is not secret
    q(".giveVal").addEventListener("click", () => { const v = q(".val").value; if (v.trim()) this.act("setup_value", v); });
    q(".val").addEventListener("keydown", (e) => { if (e.key === "Enter") q(".giveVal").click(); });
    q(".pick").addEventListener("click", () => q(".found").value && this.act("setup_value", "file:" + q(".found").value));
    q(".giveJson").addEventListener("click", () => { const v = q(".json").value; if (v.trim()) { q(".json").value = ""; this.act("setup_value", v); } });
    q(".giveIds").addEventListener("click", () => { // Google's personal setup shows the two: a Desktop app's client, made of them
      const id = q(".cid").value.trim(), sec = q(".csec").value.trim();
      if (!id || !sec) return;
      q(".csec").value = "";
      this.act("setup_value", JSON.stringify({ installed: { client_id: id, client_secret: sec } }));
    });
    q(".signin").addEventListener("click", async () => {
      if (this.settling()) return; // a tap meant for the step before (the Pixel, build 58: her sign-in started unasked)
      if (window.NinaApp?.open) { // her app: the system browser, given the page once known (a blank one first would replace her own page)
        const r = await this.act("setup_signin");
        const u = this.v?.active?.signin?.url;
        if (!r?.error && u) window.NinaApp.open(u);
        return;
      }
      const w = this.tab("about:blank"); // opened by the click itself (a page opened later is blocked)
      const r = await this.act("setup_signin");
      const u = this.v?.active?.signin?.url;
      if (r?.error || !u) { w?.close?.(); return; }
      if (w) w.location.href = u; else this.open(u);
    });
    q(".link").addEventListener("click", () => this.act("setup_link"));
    q(".check").addEventListener("click", () => this.act("setup_check"));
    q(".back").addEventListener("click", () => this.act("setup_back")); // its page: Open the page (Google's pages cut the tab's name: a new tab each time)
    q(".next").addEventListener("click", () => {
      if (this.settling()) return;
      const a = this.v?.active, manual = a?.current?.manual, ok = a?.result?.ok;
      go(manual ? "setup_done" : "setup_next", "", manual || ok ? this.page(1) : "");
    });
    q(".short").addEventListener("click", () => this.act("setup_done"));
    q(".close").addEventListener("click", () => this.act("setup_close"));
    q(".narrate").addEventListener("change", (e) => { if (!e.target.checked) { window.speechSynthesis?.cancel(); window.NinaApp?.hush?.(); } this.act("setup_narrate", e.target.checked ? "on" : "off"); });
    // No Restart button (the maintainer, 2026-12-05): an integration that wrote what her start reads restarts her by
    // itself once finished (nina-live setup: view.restarting). The message stays until her stream is back; then her
    // own setup page reloads (her setup again if it is still open, else her screen), and her settings card takes her
    // new state.
    { const st = stageStream(PANEL); // her stream down and up again: she is back
      st.addEventListener("down", () => { if (this.restarting) this.wentDown = true; });
      st.addEventListener("up", () => {
        if (!this.restarting || !this.wentDown) return;
        this.restarting = false;
        q(".msg").textContent = "she is back: her new keys are in use";
        P.state().then((s) => {
          const v = s.facts?.settings?.setup;
          if (/\/setup\.html$/.test(location.pathname)) { location.href = v?.active ? location.href : "shell.html"; return; }
          this.take(v);
        }).catch(() => location.reload());
        setTimeout(() => { if (q(".msg").textContent.startsWith("she is back")) q(".msg").textContent = ""; }, 8000);
      }); }
    q(".refresh").addEventListener("click", () => this.act("setup_status", "", "checking…"));
  }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    P.state().then((s) => this.take(s.facts?.settings?.setup)).catch(() => (this.root.querySelector(".msg").textContent = "her panel is not reachable"));
    stageStream(PANEL).addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev === "settings") this.take(e.setup);
      else if (e.ev === "wa_status") this.qr(e);
      else if (e.ev === "setup_say") this.speak(e.text);
    });
  }
  // speak: her narration with the browser's own speech (the user, 2026-11-28: no Gemini Live during a first setup,
  // there is no key yet). Chrome (and Chromium's): the Web Speech API, an English voice, a new line cutting the
  // last; Firefox, or a browser without speech (her app's WebView may have none): the text alone. Only a card
  // on the screen speaks (a second page with the same card stays quiet), and only with "Nina says each step" on.
  speak(text) {
    if (!text || !this.v?.narrate || document.visibilityState !== "visible" || !this.isConnected || this.offsetParent === null) return;
    if (window.NinaApp?.say) { window.NinaApp.say(text); return; } // her app: the device's own voice (Android's text-to-speech; its WebView has none)
    const ss = window.speechSynthesis;
    if (!ss || /Firefox\//.test(navigator.userAgent)) return;
    const u = new SpeechSynthesisUtterance(text);
    const vs = ss.getVoices(), lang = (navigator.language || "en-US").toLowerCase();
    u.voice = vs.find((v) => /^en/i.test(v.lang) && /Google/i.test(v.name) && v.lang.toLowerCase() === lang)
      || vs.find((v) => /^en/i.test(v.lang) && /Google/i.test(v.name)) || vs.find((v) => /^en/i.test(v.lang)) || null;
    u.lang = u.voice?.lang || "en-US"; u.rate = 1.0;
    ss.cancel(); // a new step's words, not after the last one's
    ss.speak(u);
  }
  // the one tab of the guide: each step's page in it (NinaApp.open on her tablet: its system browser)
  tab(url) {
    if (window.NinaApp?.open && url !== "about:blank") { window.NinaApp.open(url); return null; }
    return window.open(url, "nina-setup");
  }
  open(url) { if (url) this.tab(url); }
  // the page of the step d steps from this one ("" none, or past the last)
  page(d) {
    const a = this.v?.active; if (!a || a.done) return "";
    const it = (this.v.integrations || []).find((x) => x.id === a.integration);
    return it?.pages?.[a.step + d] || "";
  }
  // saveServices: the Google services ticked now, kept; the list is not drawn again from her state while it is sent
  async saveServices() {
    const on = [...this.root.querySelectorAll(".svcs input:checked")].map((x) => x.value);
    this.svcDirty = (this.svcDirty || 0) + 1; // ticks in quick succession: drawn again once the last is kept
    try { await this.act("setup_services", on.join(",")); } finally { this.svcDirty--; } // a failed send: drawn again from her state
  }
  settling() { return Date.now() < (this.settleUntil || 0); } // the step just changed: its Next and Sign in not yet
  async act(action, arg, wait) {
    const m = this.root.querySelector(".msg");
    if (wait) m.textContent = wait;
    const r = await P.act(action, arg || "").catch((e) => ({ error: String(e) }));
    m.textContent = r?.error ? r.error : "";
    if (r?.error) m.scrollIntoView?.({ block: "nearest" }); // below the list: out of sight, a refused Sign in looked like nothing (the Fire 7, 2026-12-12)
    return r;
  }
  qr(e) {
    const q = (x) => this.root.querySelector(x);
    if (e.state === "qr" && e.png) { q(".qr").style.display = "block"; q(".qr img").src = e.png; }
    else { q(".qr").style.display = "none"; if (e.state === "linked") this.act("setup_check"); }
  }
  take(v) {
    if (!v) return;
    this.v = v;
    const q = (x) => this.root.querySelector(x);
    q(".narrate").checked = !!v.narrate;
    if (v.restarting && !this.restarting) { // she restarts by herself (her setup finished what her start reads)
      this.restarting = true; this.wentDown = false;
      q(".msg").textContent = "restarting: back in a few seconds";
    }
    // her setup page's "Back to Nina": how her setup stands (setup.html shows it only when nothing brings her back)
    this.dispatchEvent(new CustomEvent("nina-setup-state", { bubbles: true, composed: true,
      detail: { active: !!v.active, restarting: !!this.restarting } }));
    // the integrations: what each gives her, whether it works, Add
    const box = q(".ints"); box.replaceChildren();
    const ok = Object.fromEntries((v.integrations || []).map((i) => [i.id, i.status?.ok]));
    const only = this.c.only ? new Set(this.c.only) : null, skip = new Set(this.c.skip || []);
    const shown = (v.integrations || []).filter((i) => (only ? only.has(i.id) : !skip.has(i.id)));
    this.style.display = shown.length ? "" : "none"; // no step of its own left (each plugin's card has its own): no card
    const busy = v.active && !v.active.done ? v.active.integration : ""; // the one being set up: no Add, no old badge
    for (const it of shown) {
      const row = document.createElement("div"); row.className = "item";
      const what = document.createElement("div"); what.className = "what";
      const b = document.createElement("b"); b.textContent = it.title;
      const pill = document.createElement("span");
      pill.className = "pill " + (it.id === busy ? "opt" : it.status?.ok ? "ok" : it.status ? (it.optional ? "opt" : "bad") : "opt");
      pill.textContent = it.id === busy ? "in progress" : it.status?.ok ? "works" : it.status ? (it.optional ? "optional" : "not set") : "…";
      const d = document.createElement("div"); d.textContent = it.why + (it.status?.detail ? " · " + it.status.detail : "");
      what.append(b, pill, d);
      const add = document.createElement("button"); add.className = it.status?.ok ? "ghost" : "";
      add.textContent = it.status?.ok ? "Again" : "Add";
      const blocked = (it.needs || []).filter((n) => !ok[n]);
      if (blocked.length) add.title = "first: " + blocked.join(", ");
      add.addEventListener("click", () => { if (!it.status?.ok) this.open(it.pages?.[0]); this.act("setup_add", it.id); }); // what works needs no page
      row.append(what);
      if (it.id !== busy) row.append(add);
      if (it.forget && it.status?.ok && it.id !== busy) { // her key taken away (kept as .prev): she restarts into her setup; asked twice
        const rm = document.createElement("button"); rm.className = "ghost"; rm.textContent = "Remove";
        rm.title = "Take this key away from her (the file is kept as .prev); she restarts and asks for one";
        rm.addEventListener("click", () => {
          if (rm.dataset.sure) return this.act("setup_forget", it.id, "removing…");
          rm.dataset.sure = "1"; rm.textContent = "Remove: sure?";
          setTimeout(() => { delete rm.dataset.sure; rm.textContent = "Remove"; }, 4000);
        });
        row.append(rm);
      }
      const gv = v.google || {};
      if (it.id === "google" && (gv.signed_in || gv.prev)) { // her sign-in (creds): the account, what it allows; Sign out (revoked, kept as .prev)
        const acct = document.createElement("div");
        const names = { "calendar.events": "Calendar", tasks: "Tasks", "photoslibrary.appendonly": "Photos", "photoslibrary.readonly.appcreateddata": "Photos", "photospicker.mediaitems.readonly": "Photos", "gmail.readonly": "Gmail", "gmail.compose": "Gmail", "cloud-platform": "Google Cloud" };
        const allowed = [...new Set((gv.scopes || []).map((x) => names[x]).filter(Boolean))];
        acct.textContent = gv.signed_in
          ? `signed in${gv.account ? " as " + gv.account : ""}${allowed.length ? " · allows " + allowed.join(", ") : ""}${gv.granted ? " · since " + new Date(gv.granted).toLocaleDateString() : ""}`
          : "signed out (the old sign-in kept as .prev)";
        what.append(acct);
        if (gv.signed_in) {
          const out = document.createElement("button"); out.className = "ghost"; out.textContent = "Sign out";
          out.title = "Revoke her sign-in at Google (the file is kept as .prev)";
          out.addEventListener("click", () => this.act("setup_signout", "", "signing out…"));
          row.append(out);
        }
      }
      box.appendChild(row);
      const gp = it.id === "google" && googleProjects(gv); // the person's own projects, under the row: their dashboards
      if (gp) {                                             // (the user, 2026-12-18)
        const pj = document.createElement("div"); pj.className = "projects";
        const t = document.createElement("div"); t.textContent = gp.text; pj.append(t);
        const line = document.createElement("div"); line.className = "pj";
        for (const l of gp.links) {
          const b = document.createElement("button"); b.className = "ghost"; b.textContent = l.title + " ↗";
          b.addEventListener("click", () => this.open(l.url)); line.append(b);
        }
        pj.append(line); box.appendChild(pj);
      }
    }
    // the integration being added: its step
    const a = v.active, g = q(".guide");
    g.style.display = a ? "block" : "none";
    if (!a) return;
    q(".gt").textContent = a.title;
    q(".gs").textContent = a.done ? "done" : `step ${a.step + 1} of ${a.of}`;
    const key = `${a.integration}:${a.step}:${a.done}`; // a new step: its Next and Sign in wait a moment (a double tap's
    if (key !== this.stepKey) { this.stepKey = key; this.settleUntil = Date.now() + 800; g.scrollIntoView?.({ block: "nearest" }); } // second)
    const c = a.done ? null : a.current; this.cur = c;
    for (const x of this.root.querySelectorAll(".in")) x.style.display = c && x.classList.contains(c.input) ? "" : "none";
    q(".stt").textContent = c ? c.title : (a.status?.ok ? "Set and working." : "Not complete.");
    q(".txt").textContent = c ? c.text : a.status?.detail || "";
    q(".say").textContent = c?.say || "";
    q(".open").style.display = c?.url ? "" : "none";
    q(".again").style.display = c?.say ? "" : "none";
    for (const k of [".back", ".check", ".next"]) q(k).style.display = c ? "" : "none"; // no Skip: Back, Check, Next
    q(".back").style.display = c && a.step > 0 ? "" : "none";
    q(".check").style.display = c && !c.manual && c.input !== "signin" ? "" : "none";
    q(".short").style.display = c?.shortcut ? "" : "none"; q(".short").textContent = c?.shortcut || "";
    q(".next").textContent = c?.manual ? "Done" : "Next"; // the words she says ("press Next", "press Done")
    if (c?.input === "services" && !this.svcDirty) { // the Google services: ticked as chosen; Gmail shown, not offered
      const box = q(".svcs"); box.replaceChildren();
      for (const sv of v.google_services || []) {
        const lab = document.createElement("label"); lab.className = "g";
        const cb = document.createElement("input"); cb.type = "checkbox"; cb.value = sv.id; cb.checked = !!sv.on; cb.disabled = !!sv.off;
        cb.addEventListener("change", () => this.saveServices()); // each tick kept at once: no button (the user, 2026-12-10)
        const t = document.createElement("span"); t.textContent = `${sv.title}: ${sv.off || sv.why}`;
        lab.append(cb, t); box.appendChild(lab);
      }
    }
    if (c?.input === "text") q(".val").placeholder = c.placeholder || "";
    if (c?.input === "client") {
      const f = q(".found"); f.replaceChildren();
      for (const n of a.clients || []) { const o = document.createElement("option"); o.value = o.textContent = n; f.appendChild(o); }
      f.parentElement.style.display = (a.clients || []).length ? "" : "none";
    }
    const r = a.result, res = q(".res"); res.replaceChildren(); res.className = "res" + (r ? (r.ok ? " ok" : " bad") : "");
    if (r) {
      const d = document.createElement("div"); d.textContent = (r.ok ? "✓ " : "✗ ") + (r.detail || ""); res.appendChild(d);
      if (r.hint && !r.ok) { const h = document.createElement("div"); h.className = "hint"; h.textContent = r.hint; res.appendChild(h); }
    }
    const ra = resultActions(r); // a failure the person fixes on a page: its button with the result, Check's own words
    if (ra.open) {
      const b = document.createElement("button"); b.className = "go"; b.textContent = ra.openTitle + " ↗";
      b.addEventListener("click", () => this.open(ra.open)); res.appendChild(b);
      q(".open").style.display = "none"; // not a second, unnamed one
    }
    q(".check").textContent = ra.check;
    if (c) { // the sign-in step: its button alone, then the tick and Next alone (signinActions)
      const s = signinActions(c, r);
      q(".in.signin").style.display = s.signin ? "" : "none";
      q(".next").style.display = s.next ? "" : "none";
      q(".next").classList.toggle("go", s.go);
    }
  }
}

// resultActions: what a step's result offers (nina-controller, 2026-12-17: Google Cloud's terms, every new account:
// a way on). open: the page where the person does what its hint asks ("" none); check: the words of Check.
// googleProjects: the person's own projects on her setup card's Google row (nina-live setup/google projectLinks): their
// names and ids, that she runs on Google's free tier, and each project's dashboard, opened in the browser as the
// signed-in account. No billing, no pricing (the user, 2026-12-18). Nothing when no project is kept, or no one is
// signed in.
function googleProjects(gv) {
  const ps = gv?.signed_in ? (gv.projects || []).filter((p) => p.dashboard) : [];
  if (!ps.length) return null;
  return {
    text: `Your projects: ${ps.map((p) => `${p.title} (${p.id})`).join(" · ")}. ${gv.projects_note || ""}`.trim(),
    links: ps.map((p) => ({ title: `${p.title} dashboard`, url: p.dashboard })),
  };
}

// sourceChoice: a plugin several marketplaces list (nina-live market onePerName's sources): its card's line ("installed
// from X", or "from X"), and the choice of marketplace, each with its version, the one shown chosen; null when one
// marketplace lists it (the user's Pixel, 2026-12-18: two marketplaces, every plugin twice).
// offeredHere: her store's plugins on this device: one for another device (v.target: host, android, ios; its targets,
// its plugin.yaml's) or needing what this deployment has not (v.has) is not offered; one installed stays listed
function offeredHere(v) {
  const has = new Set(v.has || []);
  const forHere = (p) => !v.target || !(p.targets || []).length || p.targets.includes(v.target);
  return (v.available || []).filter((p) => p.installed || (forHere(p) && !(p.needs || []).some((n) => !has.has(n))));
}

// targetsLine: the devices a plugin is deployed on (its plugin.yaml's targets), as her store says them
const TARGET_WORDS = { host: "computers", android: "Android", ios: "iPhone and iPad" };
function targetsLine(ts) {
  return (ts || []).length ? ` · for ${ts.map((t) => TARGET_WORDS[t] || t).join(" and ")}` : "";
}

function sourceChoice(p) {
  const src = p?.sources || [];
  if (src.length < 2) return null;
  const inst = src.find((x) => x.installed);
  return {
    mark: inst ? `installed from ${inst.marketplace}` : `from ${p.marketplace}`,
    options: src.map((x) => ({ value: `${p.name}@${x.marketplace}`, selected: x.marketplace === p.marketplace,
      text: `${x.marketplace}${x.official ? " (official)" : ""} · ${x.version || "?"}${x.installed ? " · installed" : ""}` })),
  };
}

function resultActions(r) {
  const fix = !!(r && !r.ok);
  return { open: fix && r.open ? r.open : "", openTitle: (fix && r.open_title) || "Open the page", check: (fix && r.retry) || "Check" };
}

// ---- her task models: where her tasks (and her WhatsApp answers) think (2026-11-26; the user, 2026-12-05) ----
// Remote or this machine, like her narration. Remote: the Gemini models of her config and those her key's list names
// (Refresh models: read from Google, none asked anything), each on or off and moved up or down; the first on is tried
// first, a busy or silent one (20 s) rests and the next answers, and the first is tried again when its rest is over
// (the maintainer, 2026-12-09). How much they think: low, medium, high (task_thinking). This machine: one Ollama model,
// by name (gpt-oss:20b). Saved with her settings (task_models).
class NinaModelsCard extends NinaBase {
  get css() {
    return `
      .ml { background: rgba(0,0,0,.35); border-radius: 10px; padding: 4px 8px; }
      .m { display: flex; align-items: center; gap: 8px; padding: 4px 0; font-size: .92em; }
      .m .n { flex: 1; } .m .p { color: rgba(255,255,255,.6); font-size: .85em; }
      .m button { flex: none; width: 30px; height: 26px; padding: 0; } .m.off .n { opacity: .5; }
      .where { display: flex; gap: 16px; align-items: center; margin: 2px 0 8px; font-size: .92em; }
      .where label { display: flex; align-items: center; gap: 6px; cursor: pointer; }
      .lm { display: flex; gap: 8px; align-items: center; font-size: .9em; } .lm input { flex: 1; min-width: 0; }
      .m .r { color: #f0b37a; font-size: .8em; } .m .u { color: #8fd18f; font-size: .8em; }
      .think { display: flex; gap: 14px; align-items: center; margin: 8px 0 2px; font-size: .92em; }
      .think label { display: flex; align-items: center; gap: 6px; cursor: pointer; }
      [hidden] { display: none !important; }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("explain", 2, "mdi:brain", "Her models", "where her tasks think, and with which models");
    el.innerHTML = `<div class="where"><span class="note">where</span>
        <label><input type="radio" name="w" value="remote"> remote: Gemini</label>
        <label><input type="radio" name="w" value="local"> this machine (Ollama)</label></div>
      <div class="ml"></div>
      <div class="think"><span class="note">thinking</span>
        <label><input type="radio" name="t" value="low"> low</label>
        <label><input type="radio" name="t" value="medium"> medium</label>
        <label><input type="radio" name="t" value="high"> high</label></div>
      <div class="lm" hidden><span class="note">local model</span><input class="lmn" list="nina-local-models" placeholder="gpt-oss:20b" autocomplete="off" spellcheck="false"><datalist id="nina-local-models"></datalist></div>
      <div class="row"><button class="save">Save</button><button class="ghost refresh">Refresh models</button><span class="note msg"></span></div>
      <div class="note">Her tasks and her WhatsApp answers. Remote starts on the first Gemini model that is on; a busy or silent one (20 s) rests and the next answers, and she tries the first again when its rest is over. Refresh models reads what your key may use (after adding credits, more appear); a model your plan's quota refuses just rests. Thinking: low answers fastest. This machine: its Ollama model, nothing leaves it.</div>`;
    const q = (x) => this.root.querySelector(x);
    this.root.querySelectorAll("input[name=w]").forEach((i) => i.addEventListener("change", () => { this.where = i.value; this.dirty = true; this.show(); }));
    q(".lmn").addEventListener("input", () => (this.dirty = true));
    q(".save").addEventListener("click", () => this.save());
    q(".refresh").addEventListener("click", async () => {
      const msg = q(".msg"); msg.textContent = "reading your key's models…";
      const r = await P.act("task_models_refresh", "").catch((e) => ({ error: String(e) }));
      msg.textContent = r?.error ? "not read: " + r.error : "models read: turn on the ones to try";
      this.dirty = false; setTimeout(() => (msg.textContent = ""), 5000);
    });
    this.root.querySelectorAll("input[name=t]").forEach((i) => i.addEventListener("change", async () => {
      const msg = q(".msg");
      const r = await P.act("task_thinking", i.value).catch((e) => ({ error: String(e) }));
      msg.textContent = r?.error ? "not saved: " + r.error : "thinking: " + i.value;
      setTimeout(() => (msg.textContent = ""), 3000);
    }));
  }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    P.state().then((s) => this.take(s.facts?.settings)).catch(() => (this.root.querySelector(".ml").textContent = "her panel is not reachable"));
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "settings") this.take(e); });
  }
  async save() {
    const msg = this.root.querySelector(".msg");
    let ids;
    if (this.where === "local") {
      const m = this.root.querySelector(".lmn").value.trim() || this.root.querySelector(".lmn").placeholder;
      ids = ["ollama/" + m.replace(/^ollama\//, "")];
    } else {
      ids = this.rows.filter((r) => r.on).map((r) => r.id);
      if (!ids.length) { msg.textContent = "at least one model on"; return; }
    }
    const r = await P.act("task_models", ids.join(", "));
    msg.textContent = r.error ? "not saved: " + r.error : "saved";
    this.dirty = false;
    setTimeout(() => (msg.textContent = ""), 3000);
  }
  take(st) {
    const tm = st?.task_models;
    if (!tm) { if (st) this.root.querySelector(".ml").textContent = "no task runner in her config"; return; }
    if (this.dirty) return;
    const local = (id) => id.startsWith("ollama/");
    const active = tm.active || [], all = tm.all || [];
    this.now = tm.now || ""; this.health = tm.health || {};
    this.root.querySelectorAll("input[name=t]").forEach((i) => (i.checked = i.value === (tm.thinking || "low")));
    const remoteOn = active.filter((id) => !local(id)), remoteAll = all.filter((id) => !local(id));
    this.rows = [...remoteOn.map((id) => ({ id, on: true })), ...remoteAll.filter((id) => !remoteOn.includes(id)).map((id) => ({ id, on: false }))];
    const locals = [...new Set([...all, ...active].filter(local).map((id) => id.slice(7)))];
    this.root.querySelector("datalist").replaceChildren(...locals.map((m) => Object.assign(document.createElement("option"), { value: m })));
    const lmn = this.root.querySelector(".lmn");
    lmn.placeholder = locals[0] || "gpt-oss:20b";
    lmn.value = active.length && local(active[0]) ? active[0].slice(7) : "";
    this.where = active.length && local(active[0]) ? "local" : "remote"; // where her tasks start now
    this.show();
  }
  show() {
    this.root.querySelectorAll("input[name=w]").forEach((i) => (i.checked = i.value === this.where));
    this.root.querySelector(".ml").hidden = this.where !== "remote";
    this.root.querySelector(".lm").hidden = this.where !== "local";
    if (this.where === "remote") this.list();
  }
  list() {
    const box = this.root.querySelector(".ml");
    box.replaceChildren();
    this.rows.forEach((r, i) => {
      const row = document.createElement("div"); row.className = "m" + (r.on ? "" : " off");
      const cb = document.createElement("input"); cb.type = "checkbox"; cb.checked = r.on;
      cb.addEventListener("change", () => { r.on = cb.checked; this.dirty = true; this.list(); });
      const [prov, ...rest] = r.id.split("/");
      const n = document.createElement("span"); n.className = "n"; n.textContent = rest.join("/") + " ";
      const p = document.createElement("span"); p.className = "p"; p.textContent = prov; n.appendChild(p);
      const h = this.health?.[r.id];
      if (r.id === this.now) { const u = document.createElement("span"); u.className = "u"; u.textContent = " · in use"; n.appendChild(u); }
      else if (h?.until) {
        const mins = Math.max(1, Math.round((new Date(h.until) - Date.now()) / 60000));
        const z = document.createElement("span"); z.className = "r"; z.textContent = ` · resting ${mins} min`; z.title = h.why || ""; n.appendChild(z);
      }
      const up = document.createElement("button"); up.className = "ghost"; up.textContent = "↑"; up.disabled = i === 0;
      up.addEventListener("click", () => { [this.rows[i - 1], this.rows[i]] = [this.rows[i], this.rows[i - 1]]; this.dirty = true; this.list(); });
      const dn = document.createElement("button"); dn.className = "ghost"; dn.textContent = "↓"; dn.disabled = i === this.rows.length - 1;
      dn.addEventListener("click", () => { [this.rows[i + 1], this.rows[i]] = [this.rows[i], this.rows[i + 1]]; this.dirty = true; this.list(); });
      row.append(cb, n, up, dn); box.appendChild(row);
    });
  }
}

customElements.define("nina-settings-card", NinaSettingsCard);

// nina-persona-card: who is here today (persona-plugin s-76e348cd; the maintainer, 2026-12-06: a stand-in replaces Nina
// for a while). Her panel's personas event: the installed personas (Nina first), who is here, each one's choices. Who
// is here (persona NAME: her voice session opened anew, nothing else of her changes), her voice (the persona's own first,
// its alternative, then any Live voice: persona_voice), her temperament (follow her days, or hold one of her moods:
// persona_hold), its attire when it has more than one (work or weekend: persona_attire; her panel serves the chosen
// head as its face); each kept for that persona, so coming back to one restores hers.
class NinaPersonaCard extends NinaBase {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("explain", 2, "mdi:account-switch", "Who is here today", "Nina, or one who stands in for her a while");
    el.innerHTML = `
      <div class="row"><label>Who is here</label><select class="who"></select></div>
      <div class="row"><label>Her voice</label><select class="pvoice"></select></div>
      <div class="row"><label>Her temperament</label><select class="hold"></select></div>
      <div class="row attire-row" hidden><label>Attire</label><select class="attire"></select></div>
      <div class="note pmsg"></div>`;
    const q = (s) => this.root.querySelector(s);
    const act = (action, arg, said) => { q(".pmsg").textContent = "…"; P.act(action, arg)
      .then((r) => { q(".pmsg").textContent = r?.error ? String(r.error) : said; }).catch((e) => { q(".pmsg").textContent = String(e); }); };
    q(".who").addEventListener("change", () => { const p = this.byName(q(".who").value); act("persona", q(".who").value, p ? `${p.said} is here now` : ""); });
    q(".pvoice").addEventListener("change", () => act("persona_voice", `${q(".who").value} ${q(".pvoice").value}`, "her voice kept"));
    q(".hold").addEventListener("change", () => act("persona_hold", `${q(".who").value} ${q(".hold").value}`, q(".hold").value ? "her mood held, kept" : "she follows her days"));
    q(".attire").addEventListener("change", () => act("persona_attire", `${q(".who").value} ${q(".attire").value}`, "the attire kept"));
    P.state().then((s) => this.take(s.facts?.personas)).catch(() => {});
  }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "personas") this.take(e); });
  }
  byName(n) { return (this.st?.list || []).find((p) => p.name === n); }
  take(st) {
    if (!st?.list) return;
    this.st = st;
    const q = (s) => this.root.querySelector(s);
    const opt = (sel, items, value) => { sel.replaceChildren(...items.map(([v, label]) => { const o = document.createElement("option"); o.value = v; o.textContent = label; return o; })); sel.value = value; };
    opt(q(".who"), st.list.map((p) => [p.name, p.stands_in ? `${p.said} (stands in)` : p.said]), st.active || "nina");
    const p = this.byName(q(".who").value) || st.list[0];
    const vs = [[" ", `${p.voice} (own)`]];
    if (p.alternative) vs.push([p.alternative, `${p.alternative} (other)`]);
    for (const v of st.voices || []) if (v !== p.voice && v !== p.alternative) vs.push([v, v]);
    opt(q(".pvoice"), vs, p.chosen_voice || " ");
    opt(q(".hold"), [["", "follow her days"], ...(p.moods || []).map((m) => [m, `hold: ${m}`])], p.hold || "");
    const as = p.attires || []; // shown only for a persona with more than one head
    q(".attire-row").hidden = as.length < 2;
    if (as.length > 1) opt(q(".attire"), as.map((a) => [a, a]), p.attire || as[0]);
  }
  getCardSize() { return 3; }
}
customElements.define("nina-persona-card", NinaPersonaCard);

customElements.define("nina-activity-card", NinaActivityCard);
customElements.define("nina-surprises-card", NinaSurprisesCard);
customElements.define("nina-bubble-card", NinaBubbleCard);
customElements.define("nina-photos-card", NinaPhotosCard);
customElements.define("nina-video-card", NinaVideoCard);
customElements.define("nina-stage-card", NinaStageCard);
customElements.define("nina-media-card", NinaMediaCard);
customElements.define("nina-chat-card", NinaChatCard);
customElements.define("nina-whatsapp-card", NinaWhatsAppCard);
customElements.define("nina-models-card", NinaModelsCard);

// ---- her memory: the backups of her log (nina-live app/backup.go; the user, 2026-11-30: a release blocker) --------
class NinaBackupsCard extends NinaBase {
  get css() {
    return `
      .bl { background: rgba(0,0,0,.35); border-radius: 10px; padding: 4px 10px; }
      .b { display: flex; align-items: center; gap: 10px; padding: 5px 0; font-size: .92em; }
      .b .n { flex: 1; } .b .p { color: rgba(255,255,255,.6); font-size: .85em; }
      .b button { flex: none; padding: 3px 10px; }`;
  }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("explain", 2, "mdi:database-clock", "Her memory", "a copy of everything she knows, made every day");
    el.innerHTML = `<div class="bl"></div>
      <div class="row"><button class="now">Back up now</button><button class="ghost rst" style="display:none">Restart her</button><span class="note msg"></span></div>
      <div class="note">Her memory is one file on this device. A copy is kept each day, the last seven of them. A restore replaces her memory at her next start; the one it replaces is kept beside it.</div>`;
    const q = (x) => this.root.querySelector(x);
    q(".now").addEventListener("click", async () => {
      q(".msg").textContent = "copying…";
      const r = await P.act("backup_now", "");
      q(".msg").textContent = r.error ? "not copied: " + r.error : "copied";
    });
    q(".rst").addEventListener("click", async () => { q(".msg").textContent = "restarting her…"; await P.act("plugin_restart", "").catch(() => {}); });
  }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    P.state().then((s) => this.take(s.facts?.settings)).catch(() => (this.root.querySelector(".bl").textContent = "her panel is not reachable"));
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "settings") this.take(e); });
  }
  take(st) {
    const q = (x) => this.root.querySelector(x), bl = q(".bl");
    if (!st) return;
    const bs = st.backups;
    if (!bs) { bl.textContent = "no backups in her config"; return; }
    if (!bs.length) { bl.textContent = "none yet: the first is made at her start"; return; }
    const kb = (n) => (n > 1048576 ? (n / 1048576).toFixed(1) + " MB" : Math.round(n / 1024) + " kB");
    bl.replaceChildren(...bs.map((b) => {
      const row = document.createElement("div"); row.className = "b";
      const n = document.createElement("span"); n.className = "n"; n.textContent = new Date(b.at).toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
      const p = document.createElement("span"); p.className = "p"; p.textContent = kb(b.size);
      const r = document.createElement("button"); r.className = "ghost"; r.textContent = "Restore";
      r.addEventListener("click", async () => {
        const res = await P.act("backup_restore", b.name);
        q(".msg").textContent = res.error ? "not asked: " + res.error : "restored at her next start: " + n.textContent;
        if (!res.error) q(".rst").style.display = "";
      });
      row.append(n, p, r);
      return row;
    }));
  }
}
customElements.define("nina-backups-card", NinaBackupsCard);
// ---- her plugins: the marketplaces and what they offer (nina-live docs/design/marketplace.md) -----------------
// Her settings page's Plugins section (nina-lead's market API; the user, 2026-11-28): the marketplaces (the official
// one, and any the person added: adding one is trusting its owner), the plugins they list with Install or Uninstall
// (built-in ones come with the app), and Restart once something changed (installed plugins load at her start).
// All through her panel (plugin_… actions); the state comes in the settings event's market.
//
// The plugins as a tree (the user, 2026-12-12: listed in bulk they were hard to find): which categories there are is the
// marketplaces' word (the market's categories: [{ name, title, description, groups }]), which is a plugin's its own (its
// category, branch[/group]); one without, or of a branch not listed, is under Other.
// -> [{ key, title, line, plugins, groups: [{ key, title, plugins }] }]: the branches with something in them, in the
// marketplaces' order; a group's title "" is the branch's own. [] without categories (an older Nina or listing): a plain list
function pluginTree(plugins, categories) {
  if (!categories?.length) return [];
  const left = new Set(plugins), titled = (name) => name && name[0].toUpperCase() + name.slice(1).replaceAll("-", " ");
  const tree = categories.map((c) => {
    const by = new Map([["", []], ...(c.groups || []).map((g) => [g.name, []])]), titles = new Map((c.groups || []).map((g) => [g.name, g.title]));
    for (const p of plugins) {
      const [b, g = ""] = String(p.category || "").split("/");
      if (b !== c.name) continue;
      left.delete(p);
      if (!by.has(g)) by.set(g, []); // a group not listed: after the listed ones, by its name
      by.get(g).push(p);
    }
    const groups = [...by].filter(([, ps]) => ps.length).map(([key, ps]) => ({ key, title: titles.get(key) || titled(key), plugins: ps }));
    return { key: c.name, title: c.title || titled(c.name), line: c.description || "", groups, plugins: groups.flatMap((g) => g.plugins) };
  }).filter((b) => b.plugins.length);
  if (left.size) tree.push({ key: "", title: "Other", line: "no category given", groups: [{ key: "", title: "", plugins: [...left] }], plugins: [...left] });
  return tree;
}
// an installed plugin's state as her card shows it: its pill, a line in words under it, and whether it is not running.
// No place keeps a plugin from starting since nina-live 29efca2 (every installed plugin's tools are hers), so there is
// no "not started" of a premises' any more.
function installedState(inst) {
  if (!inst) return { pill: "", line: "", down: false };
  if (inst.off) return { pill: "off", line: "", down: false };
  if (inst.error && inst.state !== "ready") return { pill: inst.state || "", line: inst.error, down: true };
  return { pill: inst.state || "", line: "", down: false };
}
// a closed branch's count, and what in it waits for the person: "2 of 5 in use · 1 update · 1 not running"
function pluginTally(plugins, installed, used) {
  let on = 0, updates = 0, down = 0;
  for (const p of plugins) {
    const i = p.installed ? installed.get(p.name) : null;
    if (p.installed ? !i?.off : p.builtin || used?.has(p.name)) on++;
    if (i && !p.builtin && p.version && i.version && p.version !== i.version) updates++;
    if (installedState(i).down) down++;
  }
  return `${on} of ${plugins.length} in use` + (updates ? ` · ${updates} update${updates > 1 ? "s" : ""}` : "") + (down ? ` · ${down} not running` : "");
}
// A plugin's settings card on her Settings page carries the plugin's name (side.html: data-plugin on each of its
// cards, the id config-NAME on its first), and the plugin's row in the list below offers Configure when the page has
// one: a jump to that card on the same page, nothing more (the user, 2026-12-12). A plugin with no settings has no
// card and so no button; so does a page without her Settings beside the list (Home Assistant's own dashboard).
// testHere: her Plugins card offers Test on a plugin's row when the plugin is hers (installed, or in use by her
// config) and its settings card has no Test of its own (that card's Test is its own check): every plugin answers "is
// it working?", in her host's words when it brings no check (G1, nina-live plugintest.go; the Play testers)
const testHere = (p, v, used) => !!(p && (p.installed || used)) && !(v?.settings || []).some((c) => c.name === p.name && c.test);
// plugSwitch: a plugin's on/off as her switch, beside its name (the user, 2026-12-20: "now Google say off, but probably
// it's just trigger to make it off": a button labelled Off read as the plugin's state). A checkbox, checked while the
// plugin is on (the user: "use <input type="checkbox" checked="">"; nina-ui.js draws every checkbox as her switch); a
// change asks her panel to turn it the other way, and it waits, greyed, until her panel answers (the settings event
// draws the card again).
function plugSwitch(doc, name, off, act) {
  const s = doc.createElement("input");
  s.type = "checkbox";
  s.checked = !off;
  s.className = "plugsw";
  s.setAttribute("aria-label", `${name} on`);
  s.title = off ? `${name} is off: she does not use it. Tap to turn it on` : `${name} is on: she uses it. Tap to turn it off`;
  s.addEventListener("click", (e) => e.stopPropagation());
  s.addEventListener("change", () => {
    s.disabled = true;
    Promise.resolve(act(s.checked ? "plugin_enable" : "plugin_disable", name, `turning ${name} ${s.checked ? "on" : "off"}…`))
      .finally(() => { s.disabled = false; });
  });
  return s;
}
const configId = (name) => (/^[a-z0-9][a-z0-9-]{0,63}$/.test(name || "") ? `config-${name}` : "");
function configCard(doc, name) { const id = configId(name); return (id && doc?.getElementById?.(id)) || null; }
function goConfigure(doc, name) {
  const el = configCard(doc, name);
  if (!el) return false;
  el.scrollIntoView({ behavior: "smooth", block: "start" });
  el.classList.add("configure"); setTimeout(() => el.classList.remove("configure"), 1800); // which card it is, briefly
  return true;
}
// installButton: a plugin row's Install or Uninstall, as it says what it does. A plugin she ships (Google, her
// personality) with the store's later one installed is never removed: Uninstall takes that upgrade away and the
// version she ships runs again, so the button says so (claudia, 2026-12-20: a person and the tester read
// "Uninstall" there as removing the plugin).
function installButton(p) {
  if (p.builtin) return p.installed ? { label: "Use the app's own", wait: `uninstalling ${p.name}…` } : { label: "Update", wait: `installing ${p.name}…` };
  if (!p.installed) return { label: "Install", wait: `installing ${p.name}…` };
  if (p.shipped) return { label: "Back to built-in", wait: `going back to the built-in ${p.name}…`,
    title: `Remove the store's ${p.version || "upgrade"}; the ${p.name} she ships${p.shipped_version ? ` (${p.shipped_version})` : ""} runs again` };
  return { label: "Uninstall", wait: `uninstalling ${p.name}…` };
}
//   type: custom:nina-plugins-card
class NinaPluginsCard extends NinaBase {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    this.css = `.mk { display: flex; align-items: center; gap: 8px; padding: 5px 0; font-size: .9em; }
      .mk .n { flex: 1; min-width: 0; } .mk .n div { font-size: .8em; color: rgba(255,255,255,.65); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .pl { display: flex; align-items: center; gap: 10px; padding: 8px 0; border-bottom: 1px solid rgba(255,255,255,.1); }
      .pl .what { flex: 1 1 100%; min-width: 0; } .pl .what div { font-size: .85em; color: rgba(255,255,255,.78); }
      /* its name, its pills and its on/off switch on one line, the switch at the right (plugSwitch) */
      .pl .top { display: flex; align-items: center; gap: 6px; } .pl .top .pill { margin-left: 0; } .pl .top .plugsw { margin-left: auto; }
      /* its name and state, its description, then its buttons on a line of their own (the user, 2026-12-05: the
         buttons beside it squeezed the description into a narrow column, the card three screens tall) */
      .br { border-bottom: 1px solid rgba(255,255,255,.1); } .br > summary { display: flex; align-items: center; gap: 10px; padding: 12px 0; cursor: pointer; list-style: none; }
      .br > summary::-webkit-details-marker { display: none; } .br > summary::before { content: "▸"; width: 1em; opacity: .7; } .br[open] > summary::before { content: "▾"; }
      .br > summary .n { flex: 1; min-width: 0; } .br > summary .n div { font-size: .85em; color: rgba(255,255,255,.65); }
      .br > summary .tally { font-size: .85em; color: rgba(255,255,255,.78); text-align: right; } .br .in { padding: 0 0 8px 1.6em; } .br .pl:last-child { border-bottom: 0; }
      .pl button { padding: 6px 14px; } .pl { flex-wrap: wrap; } .add { display: flex; gap: 8px; margin-top: 10px; } .add input { flex: 1; min-width: 0; }
      h4 { margin: 12px 0 4px; font-size: .8em; letter-spacing: .06em; text-transform: uppercase; color: rgba(255,255,255,.6); font-weight: 600; }`;
    const el = this.frame("explain", 2, "mdi:brain", "Plugins", "what she can do, and where it comes from");
    // prem: two installed plugins each bring a whole set of rules and neither contains the other's (her panel's
    // market.premises, nina-live app/binding.go premisesChoice): which one she runs and how to run the other, above
    // the list while it holds (Nina Pocket, 2026-12-12: only her log said it)
    el.innerHTML = `<div class="note prem" hidden></div><h4>Available</h4><div class="list"><div class="empty">…</div></div>

      <h4>Marketplaces</h4><div class="mks"></div>
      <div class="add"><input class="from" placeholder="owner/repo, a git URL, or a path" autocomplete="off"><button class="ghost addmk">Add</button></div>
      <div class="note">Adding a marketplace means trusting its owner: its plugins' cards run on her screens.</div>
      <div class="row"><button class="ghost refresh">Check again</button><span class="note msg"></span></div>`;
    const q = (x) => this.root.querySelector(x);
    q(".addmk").addEventListener("click", () => { const v = q(".from").value.trim(); if (!v) return; q(".from").value = ""; this.act("plugin_market_add", v, "adding the marketplace…"); });
    q(".refresh").addEventListener("click", () => this.act("plugin_market_update", "", "checking the marketplaces…"));
    // No Restart Nina (the user, 2026-12-09): her plugins are modules she loads and unloads herself; nothing left to
    // start again by hand
    // the plugins she uses already (her deployment's, or installed: the settings event's plugins) show as in use
    const inUse = (st) => { this.used = new Set((st?.plugins || []).map((p) => p.name)); };
    P.state().then((s) => { inUse(s.facts?.settings); this.take(s.facts?.settings?.market); }).catch(() => (q(".msg").textContent = "her panel is not reachable"));
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "settings" && e.market) { inUse(e); this.take(e.market); } });
  }
  async act(action, arg, wait) {
    const m = this.root.querySelector(".msg");
    if (wait) m.textContent = wait;
    const r = await P.act(action, arg || "").catch((e) => ({ error: String(e) }));
    if (r?.error) m.textContent = r.error;
    else this.said(this.v?.last, true);
    return r;
  }
  // said: her panel's last word on the marketplace (market.last), shown once and gone after a while, as her other
  // cards' are; drawn again with every settings event it would stay for good (claudia, Pocket 200, 2026-12-20:
  // "google-services on" stayed beside Check again after the switch)
  said(t, again) {
    const m = this.root.querySelector(".msg");
    if (!t || (t === this.shown && !again)) return;
    this.shown = t; m.textContent = t;
    clearTimeout(this.tm); this.tm = setTimeout(() => { if (m.textContent === t) m.textContent = ""; }, 5000);
  }
  take(v) {
    if (!v) { this.root.querySelector(".list").innerHTML = '<div class="empty">no marketplace on her panel (an older Nina)</div>'; return; }
    this.v = v;
    const q = (x) => this.root.querySelector(x);
    this.said(v.last);
    const prem = q(".prem"); prem.hidden = !v.premises; prem.textContent = v.premises || "";
    const list = q(".list"); list.replaceChildren();
    const byName = new Map((v.installed || []).map((i) => [i.name, i]));
    const offered = offeredHere(v);
    const rowOf = (p) => {
      const row = document.createElement("div"); row.className = "pl";
      const what = document.createElement("div"); what.className = "what";
      const b = document.createElement("b"); b.textContent = p.name;
      const pill = document.createElement("span"); pill.className = "pill" + (p.installed ? " ruled" : "");
      const used = this.used?.has(p.name) && !p.installed; // her deployment's own (its config), not installed from here
      pill.textContent = p.builtin ? (p.installed ? "built in, updated" : "built in") : p.installed ? "installed" : used ? "in use" : (p.kind || "plugin");
      if (used) pill.className = "pill ruled";
      const sc = sourceChoice(p); // listed by several marketplaces: one card, the others a choice (nina-live onePerName)
      const d = document.createElement("div"); d.textContent = (p.description || "") + (p.version ? ` · ${p.version}` : "") + (p.marketplace ? ` · ${sc?.mark || "from " + p.marketplace}` : "") + targetsLine(p.targets);
      const top = document.createElement("span"); top.className = "top"; top.append(b, pill);
      what.append(top, d);
      // Configure: its settings card on this page (configCard), first of its buttons; none: no button
      const configure = () => {
        if (!configCard(document, p.name)) return;
        const x = document.createElement("button"); x.className = "ghost conf"; x.textContent = "Configure"; x.title = `${p.name}'s settings, further down this page`;
        x.addEventListener("click", () => { if (!goConfigure(document, p.name)) q(".msg").textContent = `${p.name}'s settings are not on this page`; });
        row.append(x);
      };
      if (p.shipped && !p.installed) { // she ships it (her personality: nina-core, the Pocket): installed with her, Off, never Uninstall
        pill.textContent = "installed"; pill.className = "pill ruled";
        d.textContent += ` · ships with her${p.shipped_version ? ` (${p.shipped_version})` : ""}`;
        top.append(plugSwitch(document, p.name, !!p.off, (a, n, w) => this.act(a, n, w))); // on or off, beside its name
        row.append(what); configure();
        const mini = (label, action, arg, wait) => { const x = document.createElement("button"); x.className = "ghost"; x.textContent = label;
          x.addEventListener("click", () => this.act(action, arg, wait)); row.append(x); };
        if (p.version && p.shipped_version && p.version !== p.shipped_version) // the store's later one runs in its place (nina-live withInstalled)
          mini(`Upgrade to ${p.version}`, "plugin_install", p.marketplace ? `${p.name}@${p.marketplace}` : p.name, `upgrading ${p.name}…`);
        return row;
      }
      const inst = byName.get(p.name); // installed: its process and versions (nina-live plugin-lifecycle: supervisor, store)
      if (inst && p.installed && !p.builtin) {
        const is = installedState(inst), st = is.pill;
        if (st && st !== "off") { const sp = document.createElement("span"); sp.className = "pill" + (st === "ready" ? " ruled" : ""); sp.textContent = st; top.append(sp); } // off: its switch says it
        top.append(plugSwitch(document, p.name, !!inst.off, (a, n, w) => this.act(a, n, w))); // on or off, beside its name
        const id = document.createElement("div");
        id.textContent = (inst.identity || `${inst.name}@${inst.marketplace}`) + ` · ${inst.version || "?"}` + (inst.previous ? ` · was ${inst.previous}` : "");
        what.append(id);
        if (is.line) { const er = document.createElement("div"); er.className = "why"; er.textContent = is.line; er.style.color = "#f3a39b"; what.append(er); }
        row.append(what); configure();
        const mini = (label, action, wait) => { const x = document.createElement("button"); x.className = "ghost"; x.textContent = label;
          x.addEventListener("click", () => this.act(action, p.name, wait)); row.append(x); };
        // on/off for every installed plugin, with a process or without one (its switch, beside its name): a plugin of rules
        // only (household, personality) had no Off, and off is how the person chooses which image runs when two do not
        // contain each other (2026-12-12; nina-live binding.go: the widest of those left on runs)
        if (!inst.off && inst.state) mini("Restart", "plugin_restart", `restarting ${p.name}…`);
        if (p.version && inst.version && p.version !== inst.version) mini(`Upgrade to ${p.version}`, "plugin_upgrade", `upgrading ${p.name}…`);
        if (inst.previous) mini(`Roll back to ${inst.previous}`, "plugin_rollback", `rolling ${p.name} back…`);
      } else { row.append(what); configure(); }
      let pick = null; // its marketplaces, when several list it: Install from the one chosen; installed, Switch to another
      if (sc && !used) {
        pick = document.createElement("select"); pick.className = "src"; pick.title = `${p.name} is listed by ${sc.options.length} marketplaces`;
        for (const x of sc.options) { const o = document.createElement("option"); o.value = x.value; o.textContent = x.text; o.selected = x.selected; pick.append(o); }
        row.append(pick);
        if (p.installed) {
          const sw = document.createElement("button"); sw.className = "ghost"; sw.textContent = "Switch";
          sw.title = "Install it from the marketplace chosen instead";
          sw.addEventListener("click", () => { if (pick.value !== `${p.name}@${p.marketplace}`) this.act("plugin_switch", pick.value, `switching ${p.name}…`); });
          row.append(sw);
        }
      }
      if (testHere(p, v, used)) { // is it working? her host's words when it has no check of its own
        const t = document.createElement("button"); t.className = "ghost"; t.textContent = "Test"; t.title = `whether ${p.name} is working`;
        t.addEventListener("click", () => this.act("plugin_test", p.name, `testing ${p.name}…`)); row.append(t);
      }
      if ((!p.builtin || p.upgradable) && !used) { // a builtin with a data part: its update installs here, uninstalled it is the app's own again
        const btn = document.createElement("button"); btn.className = p.installed ? "ghost" : "";
        const ib = installButton(p); btn.textContent = ib.label; if (ib.title) btn.title = ib.title;
        const id = p.marketplace ? `${p.name}@${p.marketplace}` : p.name;
        btn.addEventListener("click", () => p.installed ? this.act("plugin_uninstall", p.name, ib.wait) : this.act("plugin_install", pick ? pick.value : id, ib.wait));
        row.append(btn);
      }
      return row;
    };
    // the branches closed at first; one the person opened stays open over every redraw (an install, a state told)
    const tree = pluginTree(offered, v.categories); this.opened ||= new Set();
    if (!tree.length) list.append(...offered.map(rowOf));
    for (const b of tree) {
      const box = document.createElement("details"); box.className = "br"; box.dataset.branch = b.key; box.open = this.opened.has(b.key);
      const sum = document.createElement("summary"), n = document.createElement("div"), t = document.createElement("b"), line = document.createElement("div"), tally = document.createElement("span");
      n.className = "n"; t.textContent = b.title; line.textContent = b.line; n.append(t, line);
      tally.className = "tally"; tally.textContent = pluginTally(b.plugins, byName, this.used); sum.append(n, tally);
      sum.addEventListener("click", () => { if (box.open) this.opened.delete(b.key); else this.opened.add(b.key); }); // before it turns (Enter and Space click too)
      const inner = document.createElement("div"); inner.className = "in";
      for (const g of b.groups) {
        if (g.title) { const h = document.createElement("h4"); h.textContent = g.title; inner.append(h); }
        inner.append(...g.plugins.map(rowOf));
      }
      box.append(sum, inner); list.append(box);
    }
    if (!(v.available || []).length) list.innerHTML = '<div class="empty">no plugins listed yet: Check again</div>';
    // a plugin's settings are its own card on her settings page (added with it), not here: this card lists and installs,
    // and a plugin's Configure goes to that card
    const mks = q(".mks"); mks.replaceChildren();
    for (const mk of v.marketplaces || []) {
      const row = document.createElement("div"); row.className = "mk";
      const n = document.createElement("div"); n.className = "n";
      const b = document.createElement("b"); b.textContent = mk.name;
      const sub = document.createElement("div"); sub.textContent = mk.from + (mk.commit ? ` · ${String(mk.commit).slice(0, 7)}` : "");
      n.append(b); if (mk.official) { const o = document.createElement("span"); o.className = "pill ruled"; o.textContent = "official"; n.append(o); } n.append(sub);
      row.append(n);
      if (!mk.official) { const rm = document.createElement("button"); rm.className = "ghost"; rm.textContent = "Remove";
        rm.addEventListener("click", () => this.act("plugin_market_remove", mk.name, `removing ${mk.name}…`)); row.append(rm); }
      mks.append(row);
    }
  }
}
// A plugin's settings that have no card of the plugin's own (nina-live app/pluginconfig.go: the fields its plugin.yaml
// declares under config:, told in the settings event's market.settings). The kitchen's Mealie and Grocy addresses and
// keys and the feeds' list had fields, a place in her files and nowhere on her screens to set them (found on Nina
// Pocket, 2026-12-12): side.html gives every such plugin this card on her Settings page, tagged with its name like any
// plugin's card, so its row in the Plugins card has Configure. A secret shows only as set or not and is typed only to
// replace it; a form being edited is not redrawn under the fingers.
//   type: custom:nina-plugin-settings-card     plugin: kitchen
const pluginTitle = (name) => (name ? name[0].toUpperCase() + name.slice(1).replaceAll("-", " ") : "Plugin");
// what Save sends: every plain field as typed (empty clears it), a secret only when one was typed
function settingsValues(fields, typed) {
  const values = {};
  for (const f of fields || []) { const v = String(typed[f.key] ?? "").trim(); if (f.kind !== "secret" || v) values[f.key] = v; }
  return values;
}
class NinaPluginSettingsCard extends NinaBase {
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    this.css = `.set label { display: block; font-size: .85em; margin: 8px 0 2px; color: rgba(255,255,255,.85); }
      .set label small { color: rgba(255,255,255,.55); margin-left: 6px; } .set input { width: 100%; box-sizing: border-box; }
      .set .help { font-size: .8em; color: rgba(255,255,255,.6); margin-top: 2px; } .row { margin-top: 10px; display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }`;
    const el = this.frame("explain", 2, "mdi:tune-variant", pluginTitle(this.c.plugin), "its settings, kept on this machine");
    el.innerHTML = `<div class="set"><div class="empty">…</div></div><div class="row"></div><div class="note msg"></div>`;
    P.state().then((s) => this.take(s.facts?.settings?.market)).catch(() => (this.root.querySelector(".msg").textContent = "her panel is not reachable"));
    stageStream(PANEL).addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "settings" && e.market) this.take(e.market); });
  }
  async act(action, arg, wait) {
    const m = this.root.querySelector(".msg");
    if (wait) m.textContent = wait;
    const r = await P.act(action, arg || "").catch((e) => ({ error: String(e) }));
    m.textContent = r?.error ? r.error : (this.v?.last || "");
    return r;
  }
  take(v) {
    this.v = v;
    const name = this.c.plugin, card = (v?.settings || []).find((x) => x.name === name);
    const box = this.root.querySelector(".set"), row = this.root.querySelector(".row");
    if (!card) { box.innerHTML = '<div class="empty">no settings for it here</div>'; row.replaceChildren(); return; }
    if (this.editing) return; // typed and not saved yet: left as it is
    const inputs = {};
    box.replaceChildren();
    for (const f of card.fields || []) {
      const l = document.createElement("label"); l.textContent = f.label || f.key;
      if (f.kind === "secret") { const sm = document.createElement("small"); sm.textContent = f.set ? "set" : "not set"; l.append(sm); }
      const i = document.createElement("input"); i.autocomplete = "off"; i.spellcheck = false; i.dataset.key = f.key;
      i.type = f.kind === "secret" ? "password" : f.kind === "url" ? "url" : "text";
      if (f.kind === "secret") i.placeholder = f.set ? "kept: type to replace" : "paste it here";
      else { i.value = f.value || ""; i.placeholder = f.default || ""; }
      i.addEventListener("input", () => { this.editing = true; });
      inputs[f.key] = i; box.append(l, i);
      if (f.help) { const h = document.createElement("div"); h.className = "help"; h.textContent = f.help; box.append(h); }
    }
    const save = document.createElement("button"); save.textContent = "Save";
    save.addEventListener("click", async () => {
      const typed = Object.fromEntries(Object.entries(inputs).map(([k, i]) => [k, i.value]));
      this.editing = false; // her answer (the settings event) draws the form again, the secrets' fields empty
      const r = await this.act("plugin_config", JSON.stringify({ plugin: name, values: settingsValues(card.fields, typed) }), `keeping ${name}'s settings…`);
      if (r?.error) this.editing = true;
    });
    row.replaceChildren(save);
    if (card.test) { // its own check with what is saved
      const test = document.createElement("button"); test.className = "ghost"; test.textContent = "Test";
      test.addEventListener("click", async () => {
        if (this.editing) { this.root.querySelector(".msg").textContent = "save first, then Test"; return; }
        await this.act("plugin_test", name, `testing ${name}…`);
      });
      row.append(test);
    }
    for (const f of (card.fields || []).filter((f) => f.kind === "secret" && f.set && f.from !== "setup")) {
      const clr = document.createElement("button"); clr.className = "ghost"; clr.textContent = `Forget ${f.label || f.key}`;
      clr.addEventListener("click", () => this.act("plugin_config", JSON.stringify({ plugin: name, values: { [f.key]: "-" } }), `forgetting ${name}'s ${f.key}…`));
      row.append(clr);
    }
  }
}
customElements.define("nina-plugin-settings-card", NinaPluginSettingsCard);
customElements.define("nina-setup-card", NinaSetupCard);
customElements.define("nina-plugins-card", NinaPluginsCard);
window.customCards = window.customCards || [];
window.customCards.push(
  { type: "nina-settings-card", name: "Nina: settings", description: "Her look and her temperament's tuning." },
  { type: "nina-persona-card", name: "Nina: who is here today", description: "Nina or a persona standing in for her; each one's voice and temperament." },
  { type: "nina-activity-card", name: "Nina: activity", description: "What she did lately." },
  { type: "nina-surprises-card", name: "Nina: surprises", description: "The loop workspace's surprises." },
  { type: "nina-models-card", name: "Nina: her models", description: "The models her tasks use, in order (her config's, each on or off)." },
  { type: "nina-backups-card", name: "Nina: her memory", description: "Her log's daily backups: back up now, restore at her next start." });

// for a plugin's own cards (its web/ modules, cards.json "modules"; the user, 2026-12-03: each plugin has its settings
// card and its card on her screen): her card frame and look, her panel's API and her screens' one stream. A module
// waits for it: await customElements.whenDefined("nina-chat-card") (any of her cards defined above; older modules wait
// for the retired "nina-whatsapp-card", still defined for them); then extends window.Nina.Base.
window.Nina = { Base: NinaBase, api, port: P, stream: () => stageStream(PANEL), panel: PANEL, ui }; // port: her panel's protocol (nina-port.js) // ui: her sheet and its catalog (nina-ui.js)
