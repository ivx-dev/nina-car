// nina-panels.js: her Google facilities as Google's side panel, in her look (nina-live docs/design/google-panels.md;
// the maintainer, 2026-12-13: "embedded in different cards which already exist": the Agenda card's head opens these).
// Every panel the same: a head (a small capital label, the title, its search, ↗ its Google app in its own window, ×
// close), one quick action first, then one list. Her look, not Google's: her sheet (nina-ui.js), her colours.
//
//   nina-calendar-card   her calendar as Google's calendar embed shows one, our own code to the embed's measures, the
//                        same on every screen (nina-calendar.js: Week, Month, Schedule, + an event): calendar_read
//                        {from, days}, answered as {ev: "calendar", from, days, calendar, events: [{date, time, end,
//                        all_day, title, where}]}; calendar_add {title, date, start, end, from, days}
//   nina-tasks-card      hers, Google Tasks' shape: her host's panel actions tasks_read {list}, task_add {list, title,
//                        due}, task_done {list, id}, answered as her event {ev: "tasks", list, lists: [{id, title}],
//                        items: [{id, title, due, done}]}
//   nina-keep-card       hers, Keep's shape, over her memory (what she was asked to keep: a note kept is what she
//                        recalls, a note removed is forgotten): notes_read {words}, note_add {text}, note_remove {id},
//                        answered as {ev: "notes", words, items: [{id, text, at}]}
//
// Every write is the person's own touch through her host, judged as their request is; never this page calling Google.
import "./nina-cards.js";
import * as gc from "./nina-calendar.js";
import { followAgenda } from "./nina-pages.js";
const { Base, port: P, stream } = window.Nina; // P: her panel's protocol (nina-port.js)
const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const send = (action, arg) => P.act(action, JSON.stringify(arg));

// the panels' own: the quick action's row, ticks, Keep's notes as cards, the embed (the head: nina-ui.js panelHead)
const CSS = `
  .first { display: flex; gap: 8px; align-items: center; margin: 4px 0 10px; }
  .first input.quick { flex: 1; } .first select { flex: 0 1 160px; }
  .item .tick, .item .remove { flex: none; width: 24px; height: 24px; padding: 0; border-radius: 50%; background: transparent;
    border: 2px solid rgba(255,255,255,.6); color: #fff; }
  .item .tick:hover { border-color: #d97757; background: rgba(217,119,87,.25); }
  .item.done .what { text-decoration: line-through; opacity: .6; }
  .item .remove { border: 0; background: rgba(0,0,0,.35); font-size: 13px; }
  .item .when { width: auto; min-width: 46px; }
  .notes { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 8px; }
  .notes .item { flex-direction: column; gap: 6px; border: 1px solid rgba(255,255,255,.16); border-radius: 12px; padding: 10px;
    background: rgba(0,0,0,.3); }
  .notes .item .foot { display: flex; align-items: center; justify-content: space-between; font-size: .78em; opacity: .7; }
`;
const head = (card, o) => window.Nina.ui.panelHead(card, o);

// follows: CB each time her agenda's lines change on her screens (followAgenda, over her host's stream)
const follows = (cb) => followAgenda(cb, (f) => stream().addEventListener("ev", (m) => f(JSON.parse(m.data))));

// when: a due date as the panel shows it (today, tomorrow, or its day)
export function when(due, now = new Date()) {
  if (!due) return "";
  const d = new Date(String(due).slice(0, 10) + "T00:00:00");
  if (isNaN(d)) return String(due);
  const day = (x) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const n = Math.round((day(d) - day(now)) / 864e5);
  return n === 0 ? "today" : n === 1 ? "tomorrow" : n === -1 ? "yesterday" : d.toLocaleDateString([], { day: "numeric", month: "short" });
}

class NinaCalendarCard extends Base {
  get css() { return CSS + gc.CSS; }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    this.box = this.frame("agenda", 2, "mdi:calendar-month", "", "");
    head(this, { label: "Calendar", title: this.c.title || "Her calendar", open: "https://calendar.google.com/" });
    this.mode = ["week", "month", "schedule"].includes(localStorage.getItem("nina.calendar.mode")) ? localStorage.getItem("nina.calendar.mode") : "week";
    this.anchor = new Date();
    this.name = "";
    this.draw();
    this.wire();
  }
  getCardSize() { return 8; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stream().addEventListener("ev", (m) => {
      const e = JSON.parse(m.data);
      if (e.ev !== "calendar" || !this.q || e.from !== this.q.from || e.days !== this.q.days) return; // another view's answer
      if (e.calendar) this.name = e.calendar;
      this.view = e;
      this.body();
    });
    follows(() => this.read());
    this.read();
  }
  // read: the days the view shows, from her host (with an event to add first: +)
  read(add) {
    const r = gc.range(this.mode, this.anchor);
    this.q = { from: gc.key(r.from), days: r.days };
    send(add ? "calendar_add" : "calendar_read", { ...this.q, ...(add || {}) })
      .catch((err) => { this.view = { error: add ? `The event was not added: ${err.message || err}` : "Her panel is not reachable." }; this.body(); });
  }
  draw() {
    this.box.innerHTML = `<div class="gc">${gc.headHTML(this.mode, this.anchor)}<div class="gc-sheet"><div class="gc-empty">…</div></div>${gc.footHTML(this.name)}</div>`;
    this.scrolled = false;
  }
  body() {
    const sheet = this.box.querySelector(".gc-sheet"), now = new Date(), v = this.view || {};
    sheet.innerHTML = this.mode === "month" ? gc.monthHTML(v, now) : this.mode === "schedule" ? gc.scheduleHTML(v, now) : gc.weekHTML(v, now);
    this.box.querySelector(".gc-name").textContent = this.name || "Her calendar";
    const sc = sheet.querySelector(".gc-scroll");
    if (sc && !this.scrolled) { sc.scrollTop = Math.max(0, (now.getHours() - 2) * gc.HOUR); this.scrolled = true; }
  }
  go(mode, anchor) {
    this.mode = mode; this.anchor = anchor;
    localStorage.setItem("nina.calendar.mode", mode);
    this.view = null; this.draw(); this.read();
  }
  pop(html) {
    this.box.querySelector(".gc-detail, .gc-form")?.remove();
    if (html) this.box.querySelector(".gc").insertAdjacentHTML("beforeend", html);
  }
  wire() {
    const b = this.box;
    b.addEventListener("click", (ev) => {
      const t = ev.target.closest("button, [data-ev], .gc-more");
      if (!t) return;
      if (t.classList.contains("gc-today")) return this.go(this.mode, new Date());
      if (t.dataset.dir) return this.go(this.mode, gc.step(this.mode, this.anchor, Number(t.dataset.dir)));
      if (t.classList.contains("gc-more")) return this.go("week", gc.day(t.dataset.date));
      if (t.classList.contains("gc-add")) { this.pop(gc.addHTML(new Date())); return b.querySelector(".gc-form input[name=title]")?.focus(); }
      if (t.classList.contains("gc-x") || t.classList.contains("gc-cancel")) return this.pop("");
      if (t.dataset.ev) return this.pop(gc.detailHTML(JSON.parse(t.dataset.ev)));
    });
    b.addEventListener("change", (ev) => { if (ev.target.matches(".gc-mode select")) this.go(ev.target.value, this.anchor); });
    b.addEventListener("submit", (ev) => {
      ev.preventDefault();
      const f = new FormData(ev.target), add = { title: String(f.get("title") || "").trim(), date: f.get("date"), start: f.get("start"), end: f.get("end") };
      if (!add.title) return;
      this.pop("");
      this.anchor = gc.day(add.date);
      this.draw();
      this.read(add);
    });
  }
}

class NinaTasksCard extends Base {
  get css() { return CSS; }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("agenda", 2, "mdi:checkbox-marked-circle-outline", "", "");
    const find = head(this, { label: "Tasks", title: this.c.title || "Tasks", search: "Find a task", open: "https://tasks.google.com/" });
    el.innerHTML = `<div class="first"><select class="lists" aria-label="The list"></select>
      <input class="quick" placeholder="+ Add a task" aria-label="Add a task"></div><div class="list"><div class="empty">…</div></div>`;
    const q = (s) => this.root.querySelector(s);
    this.list = ""; this.items = []; this.words = "";
    find.addEventListener("input", (e) => { this.words = e.target.value.trim().toLowerCase(); this.draw(); });
    q("select.lists").addEventListener("change", (e) => this.read(e.target.value));
    q("input.quick").addEventListener("keydown", (e) => {
      const title = e.target.value.trim();
      if (e.key !== "Enter" || !title) return;
      e.target.value = "";
      send("task_add", { list: this.list, title }).catch(() => this.say("the task could not be added"));
    });
    q(".list").addEventListener("click", (e) => {
      const b = e.target.closest?.(".tick"), it = b?.closest(".item");
      if (!it) return;
      it.classList.add("done");
      send("task_done", { list: this.list, id: it.dataset.id }).catch(() => this.say("the task could not be ticked"));
    });
  }
  getCardSize() { return 8; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stream().addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "tasks") this.take(e); });
    follows(() => this.read(this.list || ""));
    this.read("");
  }
  read(list) {
    this.list = list;
    send("tasks_read", { list }).catch(() => this.say("her tasks could not be read"));
  }
  say(text) { this.root.querySelector(".list").innerHTML = `<div class="empty">${esc(text)}</div>`; }
  // take: her host's answer: its lists (the one read chosen), its open tasks
  take(e) {
    if (e.list !== undefined) this.list = e.list;
    const sel = this.root.querySelector("select.lists");
    sel.innerHTML = (e.lists || []).map((l) => `<option value="${esc(l.id)}">${esc(l.title)}</option>`).join("");
    sel.value = this.list; sel.hidden = (e.lists || []).length < 2;
    const cur = (e.lists || []).find((l) => l.id === this.list);
    this.root.querySelector(".title").textContent = cur?.title || this.c.title || "Tasks";
    if (e.error) { this.say(e.error); return; }
    this.items = e.items || [];
    this.draw();
  }
  draw() {
    const its = this.items.filter((t) => !this.words || String(t.title).toLowerCase().includes(this.words));
    if (!its.length) { this.say(this.words ? `No task with “${this.words}”.` : "Nothing to do."); return; }
    this.root.querySelector(".list").innerHTML = its.map((t) => `<div class="item${t.done ? " done" : ""}" data-id="${esc(t.id)}">` +
      `<button class="tick" type="button" title="Done" aria-label="Done: ${esc(t.title)}"></button>` +
      `<div class="what">${esc(t.title)}</div><div class="when">${esc(when(t.due))}</div></div>`).join("");
  }
}

class NinaKeepCard extends Base {
  get css() { return CSS; }
  setConfig(c) {
    this.c = c || {};
    if (this.root) return;
    const el = this.frame("agenda", 2, "mdi:lightbulb-outline", "", "");
    const find = head(this, { label: "Keep", title: this.c.title || "Her notes", search: "Search her notes" });
    el.innerHTML = `<div class="first"><input class="quick" placeholder="Take a note…" aria-label="Take a note"></div>
      <div class="note">What she keeps is what she recalls; a note removed here is forgotten.</div>
      <div class="list notes"><div class="empty">…</div></div>`;
    const q = (s) => this.root.querySelector(s);
    this.words = "";
    let t = 0;
    find.addEventListener("input", (e) => { const w = e.target.value.trim(); clearTimeout(t); t = setTimeout(() => this.read(w), 250); });
    q("input.quick").addEventListener("keydown", (e) => {
      const text = e.target.value.trim();
      if (e.key !== "Enter" || !text) return;
      e.target.value = ""; this.all(); // her host answers with all of them
      send("note_add", { text }).catch(() => this.say("the note could not be kept"));
    });
    q(".list").addEventListener("click", (e) => {
      const b = e.target.closest?.(".remove"), it = b?.closest(".item");
      if (!it) return;
      it.remove(); this.all();
      send("note_remove", { id: it.dataset.id }).catch(() => this.say("the note could not be removed"));
    });
  }
  getCardSize() { return 8; }
  connectedCallback() {
    if (this.listening) return;
    this.listening = true;
    stream().addEventListener("ev", (m) => { const e = JSON.parse(m.data); if (e.ev === "notes" && (e.words || "") === this.words) this.take(e); });
    this.read("");
  }
  read(words) {
    this.words = words;
    send("notes_read", { words }).catch(() => this.say("her notes could not be read"));
  }
  say(text) { this.root.querySelector(".list").innerHTML = `<div class="empty">${esc(text)}</div>`; }
  all() { this.words = ""; const f = this.root.querySelector(".head input[type=search]"); if (f) f.value = ""; }
  take(e) {
    if (e.error) { this.say(e.error); return; }
    const its = e.items || [];
    if (!its.length) { this.say(this.words ? `No note with “${this.words}”.` : "No notes yet: tell her to keep something, or take a note here."); return; }
    this.root.querySelector(".list").innerHTML = its.map((n) => `<div class="item" data-id="${esc(n.id)}"><div class="what">${esc(n.text)}</div>` +
      `<div class="foot"><span>${esc(when(n.at))}</span><button class="remove" type="button" title="Remove: she forgets it" aria-label="Remove">✕</button></div></div>`).join("");
  }
}

for (const [tag, cls] of [["nina-calendar-card", NinaCalendarCard], ["nina-tasks-card", NinaTasksCard], ["nina-keep-card", NinaKeepCard]])
  if (!customElements.get(tag)) customElements.define(tag, cls);
