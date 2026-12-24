// nina-calendar.js: her calendar as Google's calendar embed shows one (the user, 2026-12-18: "use the same design, it's
// important for the user"; "same code on Pascal and on the Pixel"). Our own code, drawn to the embed's measures (taken
// on Pascal with the browser's tools: its sizes, colours and layout; none of Google's code or styles). The same on every
// screen: a desktop browser and an app's web view (where Google's own embed shows a private calendar to nobody).
//
// Three views, as the embed's menu has them: Week (an hour grid, a column a day), Month (the month's weeks, a box a
// day) and Schedule (the coming days, a row an event). A head (Today, ‹ ›, the period ▾, the view ▾), a foot (the
// calendar's name, + to add an event). No DOM and no imports here: the functions return HTML, the card wires it
// (nina-panels.js nina-calendar-card), and tests run them under node.
//
// The days come from her host (calendar_read {from, days}: {from, days, calendar, events: [{date, time, end, all_day,
// title, where}]}, times HH:MM in her zone, an event on each of its days); + is calendar_add {title, date, start, end}.

export const HOUR = 48; // px an hour in the week's grid, as the embed's
const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const DAYS = ["SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"];
const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

// key: a day as her host writes it (YYYY-MM-DD); day: a key back to a local date at its start
export const key = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
export const day = (k) => { const [y, m, d] = String(k).split("-").map(Number); return new Date(y, m - 1, d); };
const plus = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
const mins = (t) => { const [h, m] = String(t || "0:0").split(":").map(Number); return h * 60 + (m || 0); };

// range: the days a view shows around its anchor (a date): a week from its Sunday; a month's weeks, from the Sunday
// before its first day to the Saturday after its last; a schedule, four weeks from the anchor
export function range(mode, anchor) {
  const a = new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate());
  if (mode === "month") {
    const first = new Date(a.getFullYear(), a.getMonth(), 1), from = plus(first, -first.getDay());
    const last = new Date(a.getFullYear(), a.getMonth() + 1, 0);
    return { from, days: Math.round((plus(last, 6 - last.getDay()) - from) / 864e5) + 1 };
  }
  if (mode === "schedule") return { from: a, days: 28 };
  return { from: plus(a, -a.getDay()), days: 7 };
}

// step: the anchor moved one period back (-1) or on (1)
export function step(mode, anchor, dir) {
  if (mode === "month") return new Date(anchor.getFullYear(), anchor.getMonth() + dir, 1);
  return plus(anchor, dir * (mode === "schedule" ? 28 : 7));
}

// period: the head's words for what a view shows ("December 2026"; a week over two months "Nov – Dec 2026"; a
// schedule "Dec 2026 – Jan 2027")
export function period(mode, anchor) {
  const { from, days } = range(mode, anchor), to = plus(from, days - 1);
  if (mode === "month") return `${MONTHS[anchor.getMonth()]} ${anchor.getFullYear()}`;
  const short = (d) => MONTHS[d.getMonth()].slice(0, 3);
  if (from.getMonth() === to.getMonth()) return `${MONTHS[from.getMonth()]} ${from.getFullYear()}`;
  if (from.getFullYear() === to.getFullYear()) return `${short(from)} – ${short(to)} ${to.getFullYear()}`;
  return `${short(from)} ${from.getFullYear()} – ${short(to)} ${to.getFullYear()}`;
}

// clock: a time as the embed writes it: "10am", "4:30pm"; without its am/pm where a range says it once
export function clock(t, ampm = true) {
  const m = mins(t), h = Math.floor(m / 60) % 24, mm = m % 60, h12 = h % 12 || 12;
  return `${h12}${mm ? ":" + String(mm).padStart(2, "0") : ""}${ampm ? (h < 12 ? "am" : "pm") : ""}`;
}
// span: an event's times as the embed writes them: "1 – 2pm", "11 – 11:45am", "11:30am – 1pm"
export function span(from, to) {
  if (!to || to === from) return clock(from);
  if (to === "24:00") return `${clock(from)} – 12am`; // on past midnight
  const same = (mins(from) < 720) === (mins(to) < 720);
  return `${clock(from, !same)} – ${clock(to)}`;
}
const hourLabel = (h) => `${h % 12 || 12} ${h < 12 ? "AM" : "PM"}`;

// lanes: a day's timed events side by side where they overlap: each its column and the columns of its cluster
export function lanes(evs) {
  const xs = evs.map((e) => ({ e, s: mins(e.time), t: Math.max(mins(e.end || e.time), mins(e.time) + 15) }))
    .sort((a, b) => a.s - b.s || b.t - a.t);
  let cluster = [], end = -1;
  const close = () => { const n = Math.max(0, ...cluster.map((x) => x.col + 1)); cluster.forEach((x) => (x.cols = n)); cluster = []; };
  for (const x of xs) {
    if (x.s >= end) { close(); end = -1; }
    const used = new Set(cluster.filter((y) => y.t > x.s).map((y) => y.col));
    x.col = 0; while (used.has(x.col)) x.col++;
    cluster.push(x); end = Math.max(end, x.t);
  }
  close();
  return xs;
}

const byDay = (view) => {
  const m = new Map();
  for (const e of view.events || []) { if (!m.has(e.date)) m.set(e.date, []); m.get(e.date).push(e); }
  return m;
};
const title = (e) => esc(e.title) + (e.where ? `, ${esc(e.where)}` : "");
const evAttrs = (e) => `data-ev="${esc(JSON.stringify({ title: e.title, where: e.where || "", date: e.date, time: e.time || "", end: e.end || "", all_day: !!e.all_day }))}"`;

// head: Today, ‹ ›, the period ▾, the view's menu
export function headHTML(mode, anchor) {
  const opt = (v, w) => `<option value="${v}"${v === mode ? " selected" : ""}>${w}</option>`;
  return `<div class="gc-head">
    <button class="gc-today" type="button">Today</button>
    <button class="gc-nav" type="button" data-dir="-1" aria-label="Previous">‹</button>
    <button class="gc-nav" type="button" data-dir="1" aria-label="Next">›</button>
    <div class="gc-period">${esc(period(mode, anchor))}</div>
    <label class="gc-mode"><span class="sr">View</span><select aria-label="View">${opt("schedule", "Schedule")}${opt("week", "Week")}${opt("month", "Month")}</select></label>
  </div>`;
}

// foot: the calendar's name and + (an event of hers)
export function footHTML(name) {
  return `<div class="gc-foot"><span class="gc-name">${esc(name || "Her calendar")}</span>
    <button class="gc-add" type="button" title="Add an event" aria-label="Add an event">+</button></div>`;
}

// weekHTML: the week as the embed's: the days' heads (SUN 13; today's number in its blue circle), all-day events in a
// strip under them, then the hour grid, the timed events as blocks in their lanes, and today's red line now
export function weekHTML(view, now = new Date()) {
  if (view.error) return `<div class="gc-empty">${esc(view.error)}</div>`;
  const from = day(view.from), evs = byDay(view), today = key(now), cols = [];
  let heads = "", allday = "", anyAll = false;
  for (let i = 0; i < (view.days || 7); i++) {
    const d = plus(from, i), k = key(d), list = evs.get(k) || [];
    heads += `<div class="gc-dh${k === today ? " today" : ""}"><div class="gc-dn">${DAYS[d.getDay()]}</div><div class="gc-dd">${d.getDate()}</div></div>`;
    const all = list.filter((e) => e.all_day);
    anyAll ||= all.length > 0;
    allday += `<div class="gc-ad">${all.map((e) => `<div class="gc-chip" ${evAttrs(e)}>${title(e)}</div>`).join("")}</div>`;
    const blocks = lanes(list.filter((e) => !e.all_day)).map((x) => {
      const top = (x.s / 60) * HOUR, h = Math.max(((x.t - x.s) / 60) * HOUR - 2, 11), w = 100 / x.cols;
      const short = x.t - x.s < 45;
      const words = short ? `<span class="gc-t1">${title(x.e)}, ${esc(clock(x.e.time))}</span>`
        : `<span class="gc-tt">${title(x.e)}</span><span class="gc-tm">${esc(span(x.e.time, x.e.end))}</span>`;
      return `<div class="gc-ev${short ? " short" : ""}" ${evAttrs(x.e)} style="top:${top}px;height:${h}px;left:calc(${x.col * w}% + 1px);width:calc(${w}% - 6px)">${words}</div>`;
    }).join("");
    const nowLine = k === today ? `<div class="gc-now" style="top:${((now.getHours() * 60 + now.getMinutes()) / 60) * HOUR}px"></div>` : "";
    cols.push(`<div class="gc-col" data-date="${k}">${blocks}${nowLine}</div>`);
  }
  let hours = "";
  for (let h = 1; h < 24; h++) hours += `<div class="gc-h" style="top:${h * HOUR}px"><span>${hourLabel(h)}</span></div>`;
  return `<div class="gc-week">
    <div class="gc-heads"><div class="gc-gut"></div>${heads}</div>
    ${anyAll ? `<div class="gc-alls"><div class="gc-gut"></div>${allday}</div>` : ""}
    <div class="gc-scroll"><div class="gc-grid" style="height:${24 * HOUR}px"><div class="gc-gut">${hours}</div>${cols.join("")}</div></div>
  </div>`;
}

// monthHTML: the month's weeks, a box a day (its number; the first of a month "Dec 1"; today's in its circle), the
// all-day events as bars, the timed ones as a dot, their start and their words; more than fit: "N more"
export function monthHTML(view, now = new Date(), fit = 3) {
  if (view.error) return `<div class="gc-empty">${esc(view.error)}</div>`;
  const from = day(view.from), evs = byDay(view), today = key(now), boxes = [];
  for (let i = 0; i < (view.days || 35); i++) {
    const d = plus(from, i), k = key(d), list = (evs.get(k) || []).slice()
      .sort((a, b) => (b.all_day ? 1 : 0) - (a.all_day ? 1 : 0) || mins(a.time) - mins(b.time));
    const num = d.getDate() === 1 ? `${MONTHS[d.getMonth()].slice(0, 3)} ${d.getDate()}` : d.getDate();
    const items = list.slice(0, fit).map((e) => e.all_day ? `<div class="gc-chip" ${evAttrs(e)}>${title(e)}</div>`
      : `<div class="gc-mi" ${evAttrs(e)}><span class="gc-dot"></span><span class="gc-mt">${esc(clock(e.time))}</span> ${title(e)}</div>`).join("");
    const more = list.length > fit ? `<div class="gc-more" data-date="${k}">${list.length - fit} more</div>` : "";
    boxes.push(`<div class="gc-box" data-date="${k}">${i < 7 ? `<div class="gc-dn">${DAYS[d.getDay()]}</div>` : ""}<div class="gc-num${k === today ? " today" : ""}">${num}</div>${items}${more}</div>`);
  }
  return `<div class="gc-month" style="grid-template-rows:repeat(${Math.ceil(boxes.length / 7)}, minmax(0, 1fr))">${boxes.join("")}</div>`;
}

// scheduleHTML: the coming days with events, a row each (the day's number in its circle, "DEC, FRI"), each event its
// dot, times and words; today's red line now; at the end how far it shows, and more
export function scheduleHTML(view, now = new Date()) {
  if (view.error) return `<div class="gc-empty">${esc(view.error)}</div>`;
  const from = day(view.from), evs = byDay(view), today = key(now), rows = [];
  for (let i = 0; i < (view.days || 28); i++) {
    const d = plus(from, i), k = key(d), list = (evs.get(k) || []).slice()
      .sort((a, b) => (b.all_day ? 1 : 0) - (a.all_day ? 1 : 0) || mins(a.time) - mins(b.time));
    if (!list.length && k !== today) continue;
    const label = `${MONTHS[d.getMonth()].slice(0, 3).toUpperCase()}, ${DAYS[d.getDay()]}`;
    const lines = list.map((e) => `<div class="gc-si" ${evAttrs(e)}><span class="gc-dot"></span><span class="gc-st">${e.all_day ? "All day" : esc(span(e.time, e.end))}</span><span class="gc-sw">${title(e)}</span></div>`);
    if (k === today) {
      const at = now.getHours() * 60 + now.getMinutes(), n = list.filter((e) => e.all_day || mins(e.time) <= at).length;
      lines.splice(n, 0, `<div class="gc-snow"></div>`);
    }
    rows.push(`<div class="gc-sd${k === today ? " today" : ""}"><div class="gc-sday"><span class="gc-num">${d.getDate()}</span><span class="gc-sl">${label}</span></div><div class="gc-sl2">${lines.join("")}</div></div>`);
  }
  const last = plus(from, (view.days || 28) - 1);
  return `<div class="gc-sched">${rows.join("")}<div class="gc-until">Showing events until ${MONTHS[last.getMonth()].slice(0, 3)} ${last.getDate()}, ${last.getFullYear()}. <button class="gc-link" type="button" data-dir="1">Look for more</button></div></div>`;
}

// addHTML: + 's form: what, the day, from and to (the next whole hour, an hour long)
export function addHTML(now = new Date()) {
  const s = new Date(now.getFullYear(), now.getMonth(), now.getDate(), now.getHours() + 1), e = new Date(s.getTime() + 36e5);
  const hm = (d) => `${String(d.getHours()).padStart(2, "0")}:00`;
  return `<form class="gc-form"><input name="title" placeholder="Add title" aria-label="Title" required>
    <div class="gc-row"><input name="date" type="date" value="${key(s)}" aria-label="Day">
    <input name="start" type="time" value="${hm(s)}" aria-label="From"><span>–</span><input name="end" type="time" value="${hm(e)}" aria-label="To"></div>
    <div class="gc-row end"><button type="button" class="gc-cancel">Cancel</button><button type="submit" class="gc-save">Save</button></div></form>`;
}

// detailHTML: an event tapped: its words, its day and times, where
export function detailHTML(e) {
  const d = day(e.date);
  const when = `${DAYS[d.getDay()].charAt(0) + DAYS[d.getDay()].slice(1).toLowerCase()}, ${MONTHS[d.getMonth()]} ${d.getDate()}` +
    (e.all_day ? "" : ` · ${span(e.time, e.end)}`);
  return `<div class="gc-detail" role="dialog" aria-label="${esc(e.title)}"><button class="gc-x" type="button" aria-label="Close">×</button>
    <div class="gc-dtitle"><span class="gc-sq"></span>${esc(e.title)}</div><div class="gc-dwhen">${esc(when)}</div>${e.where ? `<div class="gc-dwhere">${esc(e.where)}</div>` : ""}</div>`;
}

// the embed's look, measured (2026-12-18): a pale page (#f0f4f9), a white sheet with round corners, #1f1f1f words,
// #444746 labels, today #0b57d0, events #7986cb with white words, 6px corners, the now line #db372d
export const CSS = `
  .gc { position: relative; display: flex; flex-direction: column; gap: 8px; height: min(72vh, 640px); padding: 8px; box-sizing: border-box;
    background: #f0f4f9; color: #1f1f1f; border-radius: 16px; font: 400 14px/1.3 "Google Sans Text", "Google Sans", Roboto, Arial, sans-serif; }
  .gc .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .gc-head { display: flex; align-items: center; gap: 4px; min-height: 36px; }
  .gc-today, .gc-mode select { height: 36px; padding: 0 18px; border: 1px solid #747775; border-radius: 18px; background: transparent;
    color: #1f1f1f; font: 500 14px "Google Sans", Roboto, Arial, sans-serif; cursor: pointer; }
  .gc-mode { margin-left: auto; } .gc-mode select { padding: 0 12px; appearance: auto; }
  .gc-nav { width: 32px; height: 32px; border: 0; border-radius: 50%; background: transparent; color: #444746; font-size: 22px; line-height: 1; cursor: pointer; }
  .gc-nav:hover, .gc-today:hover { background: rgba(68,71,70,.08); }
  .gc-period { margin-left: 8px; font: 400 18px/28px "Google Sans", Roboto, Arial, sans-serif; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .gc-sheet { flex: 1; min-height: 0; background: #fff; border-radius: 24px; overflow: hidden; display: flex; flex-direction: column; }
  .gc-foot { display: flex; align-items: center; gap: 8px; padding: 0 4px; }
  .gc-name { font: 500 16px "Google Sans", Roboto, Arial, sans-serif; }
  .gc-add { margin-left: auto; width: 40px; height: 40px; border: 0; border-radius: 12px; background: #c2e7ff; color: #001d35; font-size: 26px; line-height: 1; cursor: pointer; }
  .gc-empty { padding: 24px; color: #444746; }
  /* week */
  .gc-week { display: flex; flex-direction: column; height: 100%; }
  .gc-heads, .gc-alls { display: grid; grid-template-columns: 56px repeat(7, 1fr); }
  .gc-dh { text-align: center; padding: 8px 0 4px; }
  .gc-dn { font: 500 11px "Google Sans", Roboto, Arial, sans-serif; letter-spacing: .8px; color: #444746; }
  .gc-dd { width: 46px; height: 46px; margin: 0 auto; display: grid; place-items: center; border-radius: 50%; font: 400 26px "Google Sans", Roboto, Arial, sans-serif; color: #444746; }
  .gc-dh.today .gc-dn { color: #0b57d0; } .gc-dh.today .gc-dd { background: #0b57d0; color: #fff; }
  .gc-alls { border-bottom: 1px solid #dde3ea; padding-bottom: 2px; }
  .gc-heads, .gc-alls, .gc-scroll { overflow-y: hidden; scrollbar-gutter: stable; } /* the heads over the grid's columns */
  .gc-ad { display: flex; flex-direction: column; gap: 2px; padding: 0 4px; border-left: 1px solid #dde3ea; }
  .gc-chip { padding: 1px 8px; border-radius: 6px; background: #7986cb; color: #fff; font: 500 12px/18px "Google Sans", Roboto, Arial, sans-serif;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis; cursor: pointer; }
  .gc-scroll { flex: 1; min-height: 0; overflow-y: auto !important; border-top: 1px solid #dde3ea; }
  .gc-grid { position: relative; display: grid; grid-template-columns: 56px repeat(7, 1fr);
    background: repeating-linear-gradient(to bottom, transparent 0, transparent ${HOUR - 1}px, #dde3ea ${HOUR - 1}px, #dde3ea ${HOUR}px); }
  .gc-grid > .gc-gut { position: relative; background: #fff; }
  .gc-h { position: absolute; right: 8px; transform: translateY(-50%); font: 500 11px "Google Sans", Roboto, Arial, sans-serif; color: #444746; white-space: nowrap; }
  .gc-col { position: relative; border-left: 1px solid #dde3ea; }
  .gc-ev { position: absolute; box-sizing: border-box; padding: 3px 8px; border-radius: 6px; background: #7986cb; color: #fff; overflow: hidden;
    display: flex; flex-direction: column; cursor: pointer; box-shadow: 0 0 0 1px #fff; }
  .gc-ev.short { padding: 0 8px; justify-content: center; }
  .gc-tt { font: 500 12px/15px "Google Sans", Roboto, Arial, sans-serif; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .gc-tm, .gc-t1 { font: 400 12px/15px "Google Sans", Roboto, Arial, sans-serif; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .gc-t1 { font-size: 11px; line-height: 11px; }
  .gc-now { position: absolute; left: -1px; right: 0; height: 2px; background: #db372d; z-index: 2; pointer-events: none; }
  .gc-now::before { content: ""; position: absolute; left: -6px; top: -5px; width: 12px; height: 12px; border-radius: 50%; background: #db372d; }
  /* month */
  .gc-month { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); height: 100%; }
  .gc-box { border-left: 1px solid #dde3ea; border-bottom: 1px solid #dde3ea; padding: 4px 2px; overflow: hidden; display: flex; flex-direction: column; gap: 1px; }
  .gc-box:nth-child(7n+1) { border-left: 0; }
  .gc-box .gc-dn { text-align: center; }
  .gc-num { align-self: center; min-width: 24px; height: 24px; padding: 0 4px; display: grid; place-items: center; border-radius: 12px; font: 500 12px "Google Sans", Roboto, Arial, sans-serif; color: #1f1f1f; }
  .gc-num.today { background: #0b57d0; color: #fff; }
  .gc-mi { display: flex; align-items: center; gap: 4px; padding: 0 4px; border-radius: 4px; font: 400 12px/20px "Google Sans", Roboto, Arial, sans-serif;
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis; cursor: pointer; }
  .gc-mi:hover, .gc-si:hover { background: rgba(68,71,70,.08); }
  .gc-mt { font-weight: 500; } .gc-dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: #7986cb; }
  .gc-more { padding: 0 4px; font: 500 12px/20px "Google Sans", Roboto, Arial, sans-serif; color: #1f1f1f; cursor: pointer; }
  /* schedule */
  .gc-sched { height: 100%; overflow-y: auto; padding: 4px 8px; }
  .gc-sd { display: grid; grid-template-columns: 112px 1fr; gap: 8px; padding: 6px 0; border-bottom: 1px solid #dde3ea; }
  .gc-sday { display: flex; align-items: center; gap: 8px; align-self: start; }
  .gc-sday .gc-num { font-size: 20px; min-width: 32px; height: 32px; border-radius: 16px; font-weight: 400; }
  .gc-sd.today .gc-num { background: #0b57d0; color: #fff; } .gc-sd.today .gc-sl { color: #0b57d0; }
  .gc-sl { font: 500 11px "Google Sans", Roboto, Arial, sans-serif; color: #444746; }
  .gc-si { display: grid; grid-template-columns: 12px 140px 1fr; align-items: center; gap: 8px; padding: 4px; border-radius: 6px; font-size: 14px; cursor: pointer; }
  .gc-snow { position: relative; height: 2px; margin: 6px 0; background: #db372d; }
  .gc-snow::before { content: ""; position: absolute; left: -6px; top: -5px; width: 12px; height: 12px; border-radius: 50%; background: #db372d; }
  .gc-until { padding: 12px 4px; font-size: 13px; color: #1f1f1f; }
  .gc-link { border: 0; background: transparent; color: #0b57d0; font: 500 13px "Google Sans", Roboto, Arial, sans-serif; cursor: pointer; }
  /* an event tapped, the + form */
  .gc-detail, .gc-form { position: absolute; z-index: 5; left: 50%; top: 50%; transform: translate(-50%, -50%); width: min(92%, 360px);
    background: #fff; color: #1f1f1f; border-radius: 16px; padding: 16px; box-shadow: 0 4px 16px rgba(0,0,0,.25); box-sizing: border-box; }
  .gc-x { position: absolute; right: 8px; top: 8px; width: 32px; height: 32px; border: 0; border-radius: 50%; background: transparent; font-size: 20px; cursor: pointer; }
  .gc-dtitle { display: flex; align-items: center; gap: 12px; font: 400 20px "Google Sans", Roboto, Arial, sans-serif; padding-right: 32px; }
  .gc-sq { flex: none; width: 14px; height: 14px; border-radius: 4px; background: #7986cb; }
  .gc-dwhen, .gc-dwhere { margin: 6px 0 0 26px; font-size: 14px; color: #444746; }
  .gc-form { display: flex; flex-direction: column; gap: 12px; }
  .gc-form input { font: 400 14px "Google Sans Text", Roboto, Arial, sans-serif; color: #1f1f1f; background: #f0f4f9; border: 0; border-radius: 8px; padding: 8px 10px; }
  .gc-form input[name=title] { font-size: 20px; background: transparent; border-bottom: 1px solid #747775; border-radius: 0; }
  .gc-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; } .gc-row.end { justify-content: flex-end; }
  .gc-cancel, .gc-save { height: 36px; padding: 0 20px; border-radius: 18px; border: 0; font: 500 14px "Google Sans", Roboto, Arial, sans-serif; cursor: pointer; }
  .gc-cancel { background: transparent; color: #0b57d0; } .gc-save { background: #0b57d0; color: #fff; }
  @media (max-width: 560px) { .gc-heads, .gc-alls, .gc-grid { grid-template-columns: 40px repeat(7, 1fr); } .gc-dd { width: 32px; height: 32px; font-size: 18px; }
    .gc-today { padding: 0 12px; } .gc-period { font-size: 16px; } .gc-si { grid-template-columns: 12px 96px 1fr; } .gc-sd { grid-template-columns: 84px 1fr; } }`;
