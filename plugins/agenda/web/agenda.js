// What is coming: Nina Live's own card (live/, NOTICE) in the native Frame. It reads one event of her panel's, `view`, and here
// that is made of her node's state. Opened, it has Live's buttons too: her calendar, her tasks and her notes, Live's own panels,
// over her node in the car (/-/nina.js).
const full = ivx.kind === "full"
const OnHome = 3    // so many on Home; the line in the Frame's head has how many there are
const Buttons = [   // as Live's page has them (nina-pages.js)
    {name: "calendar", title: "Calendar: her calendar, a week", icon: "mdi:calendar-month", card: ["nina-calendar-card", {}]},
    {name: "tasks", title: "Tasks: add, tick", icon: "mdi:checkbox-marked-circle-outline", card: ["nina-tasks-card", {}]},
    {name: "keep", title: "Keep: her notes, what she recalls", icon: "mdi:lightbulb-outline", card: ["nina-keep-card", {}]},
]
const day = at => new Date(at * 1000).toISOString()

const panel = new EventTarget(), hers = globalThis.__ninaTransport
const tell = what => panel.dispatchEvent(new MessageEvent("ev", {data: JSON.stringify(what)}))
function view() {
    const items = (ivx.state.coming ?? []).slice(0, full ? undefined : OnHome).map(c => ({
        kind: c.kind, text: c.what, at: c.at ? day(c.at) : "", end: c.end ? day(c.end) : "", all_day: c.allDay, live: c.kind === "timer",
    }))
    return {ev: "view", lines: items.length || full ? [{key: "coming.nina", text: "", items}] : []}
}
// A panel that asked to read waits for an event and does not look at the answer. So a "no" comes as the event it waits for, with
// one sentence; any other "no" fails, which the panels say themselves.
const Reads = {calendar_read: "calendar", tasks_read: "tasks", notes_read: "notes"}
function whyNot(what) {
    if (!ivx.available) return "Nina does not answer."
    if (what === "notes") return "Her notes cannot be read in this car yet."
    if (ivx.state.account === "notSignedIn") return what === "calendar" ? "No calendar is signed in." : "No task list is signed in."
    return what === "calendar" ? "The calendar does not answer." : "The task list does not answer."
}
globalThis.__ninaTransport = {
    stream: () => panel,
    async call(_, path, body) {
        if (path === "/api/state") return {facts: {view: view()}}
        const answer = await hers.call("", path, body).catch(failed => ({error: failed.message}))
        if (!answer.error) return answer
        const what = path === "/api/do" && Reads[body?.action]
        if (!what) throw new Error(answer.error)
        tell({...JSON.parse(body.arg), ev: what, error: whyNot(what)})
        return {}
    },
    socket: () => { throw new Error("no sound here") },
}
hers.stream().addEventListener("ev", event => panel.dispatchEvent(new MessageEvent("ev", {data: event.data})))
// The calendar keeps which view was chosen in the browser's storage, and a page in the car has none: here for as long as the page lives.
const kept = new Map()
Object.defineProperty(globalThis, "localStorage", {value: {getItem: name => kept.get(name) ?? null, setItem: (name, what) => kept.set(name, String(what))}})

const sheet = text => { const s = new CSSStyleSheet(); s.replaceSync(text); return s }
const dress = (card, ours) => { card.shadowRoot.adoptedStyleSheets = [...card.shadowRoot.adoptedStyleSheets, ours] }

if (full) {
    await import("./live/nina-icons.js")
    await import("./live/nina-panels.js")
    // For a finger; no way out of the car; and what is typed into, only while it is parked.
    const ours = sheet(`a.open { display: none !important } .head button.close { width: 44px; height: 44px }
        .item .tick, .item .remove { width: 40px; height: 40px } .item { min-height: 48px }
        :host(:not([parked])) :is(.gc-foot, .gc-form, input) { display: none !important }
        ha-card { min-height: 100vh; box-sizing: border-box }
        /* the calendar is wide and the screen low: of its head only the way back, in the corner of its own */
        :host(nina-calendar-card) ha-card { padding: 0 } :host(nina-calendar-card) .content { margin: 0 } .gc { height: 100vh } .gc * { text-shadow: none !important }
        :host(nina-calendar-card) .head { position: absolute; right: 8px; top: 8px; z-index: 6; margin: 0; padding: 0 }
        :host(nina-calendar-card) .head > :not(.close) { display: none !important } .gc-head { padding-right: 52px }
        .gc-box .gc-num { height: 18px } .gc-dd { width: 30px; height: 30px; font-size: 18px } .gc-dh { padding-top: 4px } .gc-nav { width: 44px; height: 44px } .gc-today, .gc-mode select { height: 44px }`)
    for (const {card: [name]} of Buttons) {
        const made = customElements.get(name).prototype, setConfig = made.setConfig
        made.setConfig = function (config) {
            setConfig.call(this, config)
            dress(this, ours)
            const park = () => {
                if (!ivx.typing) this.shadowRoot.querySelector(".gc-form")?.remove()
                this.toggleAttribute("parked", ivx.typing)
            }
            const again = () => name === "nina-calendar-card" ? this.read() : this.read(name === "nina-tasks-card" ? this.list : this.words)
            const heard = () => this.isConnected ? park() : (ivx.removeEventListener("state", heard), hers.stream().removeEventListener("up", again))
            ivx.addEventListener("state", heard)
            hers.stream().addEventListener("up", again)     // she is there again, or something of hers was missed
            park()
        }
    }
}
await import("./live/nina-domain-card.js")
const card = document.createElement("nina-domain-card")
card.setConfig({bare: true, scene: "agenda", view: "^coming\\.nina$", empty: full ? "Nothing coming in the next two days." : "", buttons: full ? Buttons : []})
// Its head is the Frame's, but for the buttons; and rows for a car's screen.
dress(card, sheet(`.head${full ? " > :not(.hbs)" : ""} { display: none !important } .content { margin: 0 } .vl.coming { font-size: 1.15em } .vl.coming li { padding: 10px 14px }
    .head .hbs { gap: 12px } .head .hb { width: 48px; height: 48px }`))
const account = document.createElement("p")    // whose calendar it is not
document.querySelector("main").append(card, account)

function show() {
    const s = ivx.state, count = (s.coming?.length ?? 0) + (s.more ?? 0)
    const trouble = {notSignedIn: "no calendar signed in", unreachable: "the calendar does not answer"}[s.account] ?? ""
    const coming = count ? `${count} coming` : trouble ? "" : "nothing coming"
    ivx.look({line: (!full && coming ? [coming] : [coming, trouble]).filter(w => w).join(" · ")})   // half a row on Home: one of the two
    account.textContent = !full ? "" : ({
        notSignedIn: "Without a calendar, only timers and routines are listed.",
        unreachable: "The calendar does not answer. Its events may be old.",
    })[s.account] ?? ""
    tell(view())
}
ivx.addEventListener("state", show)
if (ivx.state.coming) show()    // it came while the card was loading
