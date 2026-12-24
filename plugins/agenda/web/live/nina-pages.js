// nina-pages.js (acasa ha-ui, 2026-12-18): her pages and their cards, one definition for every view that draws them. Her side
// page (side.html) lays them out as pages beside her; her face card (nina-card.js) draws the same card over her face
// when a glyph of hers is tapped upright, so a thing looks the same and acts the same whichever way her screen is
// turned (the user, 2026-12-18: the routines glyph upright showed a card of words, not her Routines card; "a template
// for all the visual elements"). What a tool shows is found here, never named per tool in a view.
//
//   herPages(state, q)    her elements loaded, then pagesOf
//   pagesOf(state, q)     her pages [{path, title, icon, cards: [[tag, conf] | ["row", cards] | ["clock"]]}], her plugins'
//                         modules loaded, and the tools their cards bring up ({pages, pluginTools, logs})
//   cardsOf(cards)        a page's cards, its rows opened
//   sceneOf([tag, conf])  the scene a card shows (her logs: their own)
//   pageOf(pages, conf, scenes, tool, args)
//                         the page a tool brings up: views.json's, else the page with a card of its scene (scenes.json)
//   cardFor(pages, conf, scenes, tool, args)
//                         the card that shows a tool: on its page, else on any (its scene's); null: none of hers
// Not the shim (nina-shim.js: Home Assistant's ha-card and ha-icon, a page of cards imports it): its ha-card, defined in
// her shell, made her face card's own a block, and her chat lost its height (2026-12-18).

// her logs (what I am doing and why: the narration; what Nina did at home): the scene each one is
export const LOGS = { "nina-narration-card": "explain", "nina-home-log-card": "habits" };

// the elements her pages are made of, then her pages (pagesOf: the definitions alone, as her tests read them)
export async function herPages(state, q = new URLSearchParams()) {
  await Promise.all(["./nina-icons.js", "./nina-domain-card.js", "./nina-cards.js", "./nina-weather.js", // ha-icon, not the shim's ha-card (below)
    "./nina-narration-card.js", "./nina-sensors-card.js", "./nina-plugin-card.js"].map((m) => import(m))); // a plugin's card as data
  return pagesOf(state, q);
}

// stageOwn: what her screen tool shows where it names nothing found (her own screens: no Home Assistant's media cards to
// say it): her playlist and her gallery, as her face's stage shows them. Beside her pages the stage is the side page's
// (side.html), and before 2026-12-19 it stood only where a media card was: on her own pages it never opened (F1, the
// screen-tools exploration: "Show me my photos" on a landscape screen, "they are on the screen", and nothing was).
export const stageOwn = (q = new URLSearchParams()) => ({
  videos: { playlist: q.get("playlist") || "PLSh0S6uPqqgA" }, // the Claudia videos, as on her Home Assistant screen
  photos: { album: q.get("album") || "Nina's gallery", interval: 10 }, // her panel's album, her scenes where none
});

// AGENDA_VIEW: her agenda's lines on her screens (her calendars and lists): the Agenda card's view, and what her Tasks
// and Calendar cards follow (agendaOf)
export const AGENDA_VIEW = "^(calendar|list|todo|plugin:google_(calendar|tasks)$)";

// agendaOf: her agenda's lines of a view event as one text: it changes whenever her calendars or lists do, whoever
// changed them (a card, her voice, a task: nina-live procs.touched reads them again at once)
export const agendaOf = (lines) => (lines || []).filter((l) => new RegExp(AGENDA_VIEW).test(l.key || ""))
  .map((l) => `${l.key}\t${l.text}`).sort().join("\n");

// followAgenda: CB each time her agenda's lines change on her screens, whoever changed her calendars or lists (the
// user, 2026-12-19: a task removed from the list opened on the Agenda, and the Agenda did not follow; every card
// showing them does now: her Tasks and Calendar cards read again). ON: her host's events, each given to its function.
export function followAgenda(cb, on) {
  let last = null;
  on((e) => {
    if (e.ev !== "view") return;
    const now = agendaOf(e.lines);
    if (last !== null && now !== last) cb();
    last = now;
  });
}

export async function pagesOf(state, q = new URLSearchParams()) {
  const own = stageOwn(q);
  // her Agenda: what's coming, one list by time (nina-live app/coming.go: her calendar's next two days, her open tasks,
  // her timers, today's runs of her routines that are on); a host older than it: her calendars' and lists' lines
  const COMING = "^coming\\.nina$", COMING_NONE = "Nothing coming in the next two days.";
  const AGENDA = AGENDA_VIEW, WEATHER = "^weather", MUSIC = "^media_player", TIMERS = "^timer", ROUTINES = "^routines\\.";
  const D = (c) => ["nina-domain-card", c];
  // the pages: the dashboard's views (dashboards/nina.yaml), each card's Home Assistant card replaced by her lines
  // her own pages (the persona's, every deployment's), and the plugins' (docs/design/plugin-cards.md: each plugin's
  // web/cards.json, told by her panel in the settings event's plugins). A panel that tells no plugins (older than
  // them) gets the pages as they were (LEGACY), so nothing changes before it does.
  const CORE_HOME = [["clock"],
    D({ compact: true, scene: "weather", focus: "12% 18%", title: "Weather", icon: "mdi:weather-partly-cloudy", view: WEATHER, empty: "Ask {who} about the weather.", expand_inside: ["nina-weather-card", {}] }),
    // her radio: her own (nina-live's music on the host's MPD, no Home Assistant). On Home only its controls and what
    // plays (the user, 2026-12-05: less room on Home); its stations on the card opened large and on the Music page
    D({ scene: "music", focus: "92% 55%", title: "Radio", subtitle: "ask for a kind of music, a station, or “something”", icon: "mdi:radio", view: MUSIC, controls_only: true }),
    // her agenda: her own (nina-live agenda/, over whichever plugin keeps the calendars and lists: Google's or Home
    // Assistant's), so it is there whatever the plugins (the user, 2026-12-04: a card over an abstract interface is hers)
    ["row", [D({ compact: true, scene: "agenda", focus: "90% 45%", title: "Agenda", icon: "mdi:calendar-heart", view: COMING, view_else: AGENDA, empty: COMING_NONE }),
             D({ scene: "timers", focus: "45% 78%", title: "Timers", subtitle: "none running", icon: "mdi:timer-sand", countdown: true, view: TIMERS })]],
    // her routines: what she does by herself at a time or when something changes (nina-live routines/): all of them,
    // each with its switch and its remove (the user, 2026-12-06)
    D({ scene: "routines", focus: "50% 40%", title: "Routines", subtitle: "none kept", icon: "mdi:playlist-check", view: ROUTINES, empty: "Ask {who} to do something at a time, or when something changes." }),
    ["nina-narration-card", { max: 8, height: "320px" }]]; // what her domains did and why (narration/)
  const LEGACY = [
    { path: "home", title: "Home", icon: "mdi:home-heart", cards: [
      ["clock"],
      D({ compact: true, scene: "weather", focus: "12% 18%", title: "Weather", icon: "mdi:weather-partly-cloudy", view: WEATHER, empty: "Ask {who} about the weather.", expand_inside: ["nina-weather-card", {}] }),
      D({ compact: true, scene: "music", focus: "92% 55%", title: "Radio", icon: "mdi:radio", view: MUSIC, empty: "Ask for a kind of music, a station, or “something”." }),
      ["row", [D({ compact: true, scene: "agenda", focus: "90% 45%", title: "Agenda", icon: "mdi:calendar-heart", view: COMING, view_else: AGENDA, empty: COMING_NONE }),
               D({ scene: "timers", focus: "45% 78%", title: "Timers", subtitle: "none running", icon: "mdi:timer-sand", countdown: true, view: TIMERS })]],
      ["row", [["nina-media-card", { show: "videos", videos: own.videos }], ["nina-media-card", { show: "photos", photos: own.photos }]]],
      ["nina-narration-card", { max: 8, height: "320px" }]] },
    { path: "music", title: "Music", icon: "mdi:music", cards: [
      D({ scene: "music", title: "Music", subtitle: "ask for a kind of music, a station, or “something”", icon: "mdi:radio", height: "584px", view: MUSIC })] },
    // light and ventilation: Home Assistant's own dashboards (the user, 2026-12-03: done properly there), not her screens
    { path: "agenda", title: "Agenda", icon: "mdi:calendar-heart", cards: [
      D({ scene: "agenda", title: "Agenda", icon: "mdi:calendar-heart", height: "584px", view: COMING, view_else: AGENDA, empty: COMING_NONE })] },
    // the weather: her domain card (its scene, her words on top when she tells the weather) with today and the meteogram
    // inside (nina-weather.js: Met.no and Open-Meteo through her panel's weather_series); the Home card's tap opens the same, large
    { path: "weather", title: "Weather", icon: "mdi:weather-partly-cloudy", cards: [
      D({ scene: "weather", title: "Weather", icon: "mdi:weather-partly-cloudy", inside: ["nina-weather-card", {}] })] },
    { path: "surprises", title: "Surprises", icon: "mdi:flag", cards: [
      ["nina-surprises-card", { list_height: "210px" }], ["nina-activity-card", { list_height: "170px" }]] },
    { path: "settings", title: "Settings", icon: "mdi:account-cog", cards: [
      ["nina-setup-card", {}], ["nina-plugins-card", {}], ["nina-persona-card", {}], ["nina-settings-card", {}], ["nina-bubble-card", { room: 5 }], ["nina-models-card", {}], ["nina-narration-settings-card", {}], ["nina-backups-card", {}]] }, // the Nina view of her Home Assistant screen (dashboards/home.yaml)
  ];
  const CORE_TAIL = LEGACY.filter((p) => ["music", "agenda", "weather", "surprises", "settings"].includes(p.path)); // her music: hers since nina-live 0.5.1; her agenda (2026-12-04)
  const ours = ([tag, conf]) => tag === "nina-domain-card" && ["music", "agenda"].includes(conf?.scene); // a plugin's radio or agenda card (an older plugin's): hers are on Home
  const told = state.facts?.settings?.plugins; // [{name, title, web, cards}] or undefined (a panel before plugins)
  const pluginTools = {};
  let PAGES = LEGACY;
  if (Array.isArray(told)) {
    const home = { path: "home", title: "Home", icon: "mdi:home-heart", cards: [...CORE_HOME] }, theirs = [], theirSettings = [];
    // her skills' own cards, whichever plugin provides them (nina-narratives methodology/SKILLS-AND-PROVIDERS.md; the
    // user, 2026-12-04: the card is the skill's, a plugin provides it): her videos and photos on Home, her messages
    const provided = (skill, kind) => told.some((p) => { const v = p.provides?.[skill]; return kind ? Array.isArray(v) && v.includes(kind) : !!v; });
    const media = [provided("media", "videos") && ["nina-media-card", { show: "videos", videos: own.videos }],
      provided("media", "photos") && ["nina-media-card", { show: "photos", photos: own.photos }]].filter(Boolean);
    if (media.length) home.cards.push(["row", media]);
    // her Sensors card: her home's rooms (temperature, humidity, ventilation) whichever plugin provides their devices,
    // and the machine she runs on when supervised (the maintainer, 2026-12-08: "card should be from Nina"); it shows
    // itself only when it has one of them. Where the tuya plugin's Sensors card was (an older tuya plugin's: not twice)
    home.cards.push(["nina-sensors-card", {}]);
    // her Agenda card's facilities, as Google's side panel in her look (nina-live docs/design/google-panels.md; the
    // maintainer, 2026-12-13: in the cards she has): her calendar (Google's embed) and tasks where a plugin provides
    // the agenda, her notes (Keep: her memory) always
    const agendaButtons = [
      provided("agenda") && { name: "calendar", title: "Calendar: her calendar, a week", icon: "mdi:calendar-month", card: ["nina-calendar-card", {}] },
      provided("agenda") && { name: "tasks", title: "Tasks: add, tick", icon: "mdi:checkbox-marked-circle-outline", card: ["nina-tasks-card", {}] },
      { name: "keep", title: "Keep: her notes, what she recalls", icon: "mdi:lightbulb-outline", card: ["nina-keep-card", {}] }].filter(Boolean);
    for (const [tag, conf] of cardsOf([...home.cards, ...CORE_TAIL.flatMap((p) => p.cards)]))
      if (tag === "nina-domain-card" && conf.scene === "agenda") conf.buttons = agendaButtons;
    const mine = (x) => ours(x) || x[0] === "nina-tuya-card" // an older tuya plugin's Sensors card on Home: hers is
      || (media.length && (x[0] === "nina-media-card" || (x[0] === "row" && x[1].every(([t]) => t === "nina-media-card")))); // an older plugin's media row
    // her Communication card's facilities (the maintainer, 2026-12-13: "the communication card can take addresses and
    // opening the mail externally"): her People panel where a plugin provides contacts, Gmail in its own window
    const commButtons = [
      provided("contacts") && { name: "people", title: "People: your contacts", icon: "mdi:account-multiple", card: ["nina-people-card", {}], module: "nina-people-card.js" },
      provided("mail") && { name: "mail", title: "Mail: Gmail, in its own window", icon: "mdi:email-outline", href: "https://mail.google.com/" }].filter(Boolean);
    if (provided("messaging")) theirs.push({ path: "communication", title: "Communication", icon: "mdi:message-text", cards: [
      ["nina-chat-card", { all: true, copy: true, lines: 30, title: "Communication", height: "584px", buttons: commButtons }]] });
    const herPages = ["music", "agenda", ...(provided("messaging") ? ["communication"] : [])];
    for (const p of told) {
      const c = p.cards || {};
      for (const m of c.modules || []) await import(new URL(m, new URL(p.web, location.href)).href).catch((e) => console.warn("plugin", p.name, m, e));
      home.cards.push(...(c.home || []).filter((x) => !mine(x)));
      // its cards on her settings page (communication: her WhatsApp card), each with the plugin's name: make tags
      // them, and the Plugins card's Configure goes to the first (the user, 2026-12-12)
      theirSettings.push(...(c.settings || []).map(([tag, conf]) => [tag, conf, p.name]));
      // a slot whose card is data (cards.json "data"; nina-live docs/design/qt-view.md step 5): her nina-plugin-card
      // draws it from the plugin's Card, as a Qt view does with its own components
      for (const slot of c.data || []) {
        const card = ["nina-plugin-card", { plugin: p.name, title: p.title }];
        if (slot === "settings") theirSettings.push([...card, p.name]);
        else if (slot === "home") home.cards.push(card);
      }
      theirs.push(...(c.pages || []).filter((pg) => !herPages.includes(pg.path))); // her own pages, not a plugin's
      Object.assign(pluginTools, c.tools || {});
    }
    // a plugin with settings and no settings card of its own (the kitchen's Mealie and Grocy, the feeds' list): her
    // own card for them, after the plugins' own, tagged with its name like theirs (so its Configure is there too)
    const carded = new Set(theirSettings.map(([, , name]) => name));
    for (const st of state.facts?.settings?.market?.settings || [])
      if ((st.fields || []).length && !carded.has(st.name)) theirSettings.push(["nina-plugin-settings-card", { plugin: st.name }, st.name]);
    // her settings page: her own cards, a plugin's only when it is in. WhatsApp's is the communication plugin's own card
    // (nina-communication-card, the same on a desktop and on Nina Pocket; the maintainer, 2026-12-09): her built-in
    // nina-whatsapp-card is retired, never one of hers here (a 0.2.x plugin still names it as its card)
    const tail = CORE_TAIL.map((p) => p.path !== "settings" ? p
      : { ...p, cards: [...p.cards.slice(0, -1).map(([tag, conf]) => tag === "nina-setup-card"
            ? [tag, { ...conf, skip: theirSettings.flatMap(([t, c]) => (t === "nina-setup-card" && c.only) || []) }] : [tag, conf]), // her Setup without a plugin card's steps
          ...theirSettings, p.cards[p.cards.length - 1]] });
    PAGES = [home, ...theirs, ...tail];
  }
  // her logs (what I am doing and why: the narration; what Nina did at home: Home Assistant's plugin) at the bottom of
  // Home, each over a scene of her look as her other cards are (the user, 2026-12-02: no background, and above the rest)
  // what Nina did at home (the Home Assistant plugin's log) is in her narration card now, its commands between her
  // sentences (the user, 2026-12-02: the same moments, one list): not on Home a second time
  for (const p of PAGES) if (p.path === "home") p.cards = [...p.cards.filter(([t]) => !LOGS[t]), ...p.cards.filter(([t]) => LOGS[t] && t !== "nina-home-log-card")];
  return { pages: PAGES, pluginTools };
}

export const cardsOf = (cs) => cs.flatMap((x) => x[0] === "row" ? cardsOf(x[1]) : [x]);
export const sceneOf = ([tag, conf]) => conf?.scene || LOGS[tag] || null;
// viewOf: the page views.json names for a tool (an intent can choose among several; "*" the rest)
export const viewOf = (conf, name, args) => {
  const t = (conf?.tools || {})[name]; if (!t) return null;
  return typeof t === "string" ? t : t[(args || {}).intent] || t["*"] || null;
};
export const pageOf = (pages, conf, scenes, name, args) => {
  const v = viewOf(conf, name, args);
  if (v && pages.some((p) => p.path === v)) return v;
  const sc = scenes?.tools?.[name]; if (!sc) return null;
  // none named: the page that has a card of its scene, its own page (one card) before Home (the user, 2026-12-18: her
  // routines glyph opened words over her face, her Routines card beside her)
  const has = pages.filter((p) => cardsOf(p.cards).some((c) => sceneOf(c) === sc));
  return (has.find((p) => p.path !== "home") || has[0])?.path || null;
};
export const cardFor = (pages, conf, scenes, name, args) => {
  const sc = scenes?.tools?.[name], path = pageOf(pages, conf, scenes, name, args);
  const on = (p) => cardsOf(p.cards).find((c) => (c[1]?.tools || []).includes(name) || (sc && sceneOf(c) === sc));
  const p = pages.find((x) => x.path === path);
  return (p && on(p)) || pages.map(on).find(Boolean) || null;
};
