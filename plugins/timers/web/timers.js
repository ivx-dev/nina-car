// Her timers: Nina Live's own card (live/, NOTICE) in the native Frame. It reads one event of her panel's, `view`, and here that
// is made of her node's state. Nothing on it is pressed: a timer is set and cancelled by asking her.
const full = ivx.kind === "full"
const OnHome = 3    // so many on Home; the line in the Frame's head has how many there are

const panel = new EventTarget()
function view() {
    const timers = ivx.state.timers ?? []
    const items = timers.slice(0, full ? undefined : OnHome).map(t => ({
        number: t.number, text: t.what || "Timer", when: t.comesBack, at: t.at ? new Date(t.at * 1000).toISOString() : "",
    }))
    return {ev: "view", lines: items.length ? [{key: "timer.nina", text: "", items}] : []}
}
globalThis.__ninaTransport = {
    stream: () => panel,
    call: async (_, path) => path === "/api/state" ? {facts: {view: view()}} : {error: "not in this car"},
    socket: () => { throw new Error("no sound here") },
}

await import("./live/nina-domain-card.js")
const card = document.createElement("nina-domain-card")
card.setConfig({bare: true, scene: "timers", view: "^timer", empty: full ? "Ask {who} for one: “a timer for ten minutes”." : ""})
const ours = new CSSStyleSheet()    // its count is in the Frame's line; and rows for a car's screen
ours.replaceSync(".head { display: none !important } .content { margin: 0 } .vl.timers li { font-size: 1.15em; padding: 10px 14px }")
card.shadowRoot.adoptedStyleSheets = [...card.shadowRoot.adoptedStyleSheets, ours]
document.querySelector("main").append(card)

function show() {
    const count = (ivx.state.timers?.length ?? 0) + (ivx.state.more ?? 0)
    ivx.look({line: count ? `${count} set` : "none running"})
    panel.dispatchEvent(new MessageEvent("ev", {data: JSON.stringify(view())}))
}
ivx.addEventListener("state", show)
if (ivx.state.timers) show()    // it came while the card was loading
