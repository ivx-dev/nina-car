// nina-port.js (refactor/view-presenter, 2026-12-21; nina-live docs/design/qt-view.md, step 2): how her screens reach
// her panel. The one module that knows the transport: no view, card or page of hers builds a URL of her panel, opens
// its event stream or posts to it by itself; each asks this port. So the view protocol (what a screen hears and what
// it sends) is written down in one place, and another transport (a native shell's: Qt's, a car's) can stand in for
// her panel's HTTP without a view noticing.
//
// The view protocol, as her panel speaks it today:
//   heard   stream()          her events: "ev" and "status" (data: JSON text), "up" and "down" (the link)
//   read    state()           her state: prefs, choices, facts (screen, settings, view, narration, …)
//           recent()          her recent records (the surprises, narration)
//           conversation()    the conversation so far
//   sent    act(action, arg)  what the person did (her panel's /api/do): arg a string, or a value sent as JSON text
//           prefs(p)          her settings switched (mic, voice, wake word, …)
//           screen(s)         what this screen shows (kept on her panel, restored by a screen starting)
//           guest(scope)      a guest's link to her (a QR code and its URL): her phone, a visitor's
//   audio   audio()           a socket: this device's microphone up, her voice down (a screen away from her)
// Every answer is JSON; an answer that is not ({error} from her panel, or plain text) comes as {error}. A panel not
// reached rejects, so a view can say "her panel is not reachable".
//
// A transport is {stream(panel), call(panel, path, body, opts), socket(panel, path)}; http (below) is her panel's. A
// platform that brings its own registers it with use(t) before her modules load (globalThis.__ninaTransport).

// panelOf: where her panel is. A view's own config first (c.panel), then her own pages' (NINA_PANEL: the page is her
// panel's, whatever its port), else this host's :8770 (https: her panel behind the host's proxy).
export const panelOf = (c) => c?.panel || globalThis.NINA_PANEL ||
  (location.protocol === "https:" ? `https://${location.hostname}` : `http://${location.hostname}:8770`);

// one event stream to her panel per page, shared by every module (a browser keeps six connections to a host: a stream
// each, on two pages, left none for her panel's other requests). Her own pages may have opened it already
// (nina-stream.js, a plain script that runs first): it is found where every module looks, window.__ninaStreams.
const httpStream = (panel) => ((window.__ninaStreams ||= {})[panel] ||= (() => {
  const t = new EventTarget();
  const open = () => {
    const es = new EventSource(`${panel}/api/events`);
    for (const k of ["ev", "status"]) es.addEventListener(k, (m) => t.dispatchEvent(new MessageEvent(k, { data: m.data })));
    es.onopen = () => t.dispatchEvent(new Event("up"));
    es.onerror = () => { es.close(); t.dispatchEvent(new Event("down")); setTimeout(open, 5000); };
  };
  open();
  return t;
})());

// every answer read as text, then JSON; an error comes as {error} (a plain-text one was "Unexpected token… is not
// valid JSON" on the bubble card, 2026-11-26). keepalive: a page being left still sends it (the stage's last word).
export const http = {
  stream: httpStream,
  call(panel, path, body, opts = {}) {
    const init = body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
    if (opts.keepalive) init.keepalive = true;
    return fetch(panel + path, init).then(async (r) => { const t = await r.text(); try { return JSON.parse(t); } catch { return { error: t || r.statusText }; } });
  },
  socket: (panel, path) => new WebSocket(panel.replace(/^http/, "ws") + path),
};

const transport = () => globalThis.__ninaTransport || http;
export const use = (t) => { globalThis.__ninaTransport = t; };

// port(panel): her panel's protocol, for one panel (panelOf() when none is named).
export const port = (panel = panelOf()) => ({
  panel,
  stream: () => transport().stream(panel),
  call: (path, body, opts) => transport().call(panel, path, body, opts), // by path: window.Nina.api's, for plugins' cards
  state: () => transport().call(panel, "/api/state"),
  recent: () => transport().call(panel, "/api/recent"),
  conversation: () => transport().call(panel, "/api/conversation"),
  act: (action, arg, opts) => transport().call(panel, "/api/do",
    arg === undefined ? { action } : { action, arg: typeof arg === "string" ? arg : JSON.stringify(arg) }, opts),
  prefs: (p) => transport().call(panel, "/api/prefs", p),
  screen: (s, opts) => transport().call(panel, "/api/screen", s, opts),
  guest: (scope) => transport().call(panel, "/api/guest", { scope }),
  audio: () => transport().socket(panel, "/api/audio"),
});
