// Nina's settings: the cards of Nina Live's settings page (live/, NOTICE) in its order, over her node in the car (/-/nina.js).
// Her state says what there is: a card is here when she sends the part it is drawn from (`from`), and a piece of it when
// she does what it asks for: `does`, the names of the actions and preferences that she takes in this car. So this page
// needs no change when she learns one. `needs`: what a card is nothing without; `parts`: a piece of it, and its action.
const Cards = [
    {tag: "nina-plugins-card", from: s => s.facts?.settings?.market, needs: [], parts: {
        ".plugsw": "plugin_enable", ".pl button, .pl select": "plugin_install", ".mk button": "plugin_market_remove",
        ".add, .add + .note": "plugin_market_add", ".refresh": "plugin_market_update"}},
    {tag: "nina-persona-card", from: s => s.facts?.personas, needs: ["persona"], icon: "mdi:account-multiple", parts: {
        ".row:has(.pvoice)": "persona_voice", ".row:has(.hold)": "persona_hold", ".attire-row": "persona_attire"}},
    {tag: "nina-settings-card", from: s => s.facts?.settings, needs: [], parts: {
        ".row:has(.persona)": "look", ".wake": "wake_word", ".noisef": "noise_filter", ".row:has(.dndw)": "dnd",
        ".dndspans, .row:has(.dndadd)": "dnd_spans", ".row:has(.greetw)": "greet",
        ".row:has(input[type=range]), .reset, .content > .note:last-child": "temperament"}},
    // Her voice in a car, and not the music: the car's sound is its own.
    {tag: "nina-bubble-card", from: s => s.prefs?.bubble, needs: ["bubble"], config: {room: 2.5}, parts: {
        ".minus": "quieter", ".plus": "louder", ".hear": "sample", ".row:has(.d)": "bubble_here", ".reset": "bubble_reset"},
        words: {".sub": "how far her voice carries", ".content > .note:last-child": "Drag the bubble's edge, or − and +: her voice carries to it. The dot is you: put it where you sit, size the bubble until she is comfortable, then Save. The music has the volume in the bar."},
        style: ".plan { width: auto !important; height: 190px; margin: 0 auto; }"},     // beside it the page is dragged,
    {tag: "nina-models-card", from: s => s.facts?.settings, needs: [], parts: {     // without a task runner it says that there is none
        ".where, .lm, .save, .content > .note:last-child": "task_models",
        ".refresh": "task_models_refresh", ".think": "task_thinking"}},
]
const Before = ["dnd", "dnd_spans", "wake_word", "noise_filter"]     // of a Nina that does not say it yet

const main = document.querySelector("main"), panel = globalThis.__ninaTransport
// The sound bubble has two values. How far her voice carries is hers (`bubble`). Where the person sits is the card's
// "Comfortable at", which she takes with Save; the card draws it as the person whom a radar sees, and asks for that each
// five seconds. A car has no radar: the person says it, with the dot, with the field or with a dial.
let bubble = null, sits = 0, does = Before     // metres
const Near = 24    // pixels
const Step = 0.1, tenth = metres => Math.round(metres * 10) / 10
const call = panel.call
panel.call = (at, path, ...more) => {
    if (path !== "/api/recent") return call(at, path, ...more)
    if (!bubble || !does.includes("bubble_here")) return Promise.resolve([])
    sits ||= bubble.p?.bubble_points?.at(-1)?.[0] || 1
    return Promise.resolve([{ev: "presence", kind: "near", distance: sits}])
}
function sit(metres) {
    sits = tenth(Math.max(0.5, Math.min(metres, bubble.W - 2 * bubble.at[0])))     // on the plan
    bubble.dTyped = false
    bubble.who()
}
let later = 0
function carry(metres) {    // as the card does when its edge is let go: she keeps it, and is heard
    const to = tenth(bubble.clamp(metres)), card = bubble
    card.p = {...card.p, bubble: to}
    card.draw(to)
    clearTimeout(later)
    later = setTimeout(async () => {
        await panel.call("", "/api/prefs", {bubble: to}).catch(() => {})
        await panel.call("", "/api/do", {action: "sample", arg: ""}).catch(() => {})
        card.load()
    }, 500)
}
function dot(card) {    // drawn by the card, moved here
    const at = card.shadowRoot, plan = at.querySelector(".plan")
    let moving = false
    const from = event => {
        const p = new DOMPoint(event.clientX, event.clientY).matrixTransform(plan.getScreenCTM().inverse())
        return [p.x - card.at[0], p.y - card.at[1]]
    }
    const moved = event => { if (moving) sit(Math.hypot(...from(event))) }
    at.addEventListener("pointerdown", event => {
        if (!event.composedPath().includes(plan)) return
        const [x, y] = from(event), edge = Math.abs(Math.hypot(x, y) - (card.p?.bubble || 1)) * plan.getScreenCTM().a
        const onDot = does.includes("bubble_here") && Math.hypot(x - sits, y) <= 0.3
        // Only the dot and the edge are for a finger: one that starts elsewhere on the drawing scrolls the settings.
        plan.toggleAttribute("data-scrolls", !onDot && edge > Near)
        if (!onDot && edge <= Near) return   // the card's own
        event.stopPropagation()
        if (!onDot) return
        moving = true
        plan.setPointerCapture(event.pointerId)
    }, true)
    plan.addEventListener("pointermove", moved)
    plan.addEventListener("pointerup", event => { moved(event); moving = false })
    plan.addEventListener("pointercancel", () => moving = false)
    at.querySelector(".d").addEventListener("input", event => { sits = +event.target.value || sits })
}

// The car's dials. Within this page the right one goes from card to card; the bubble's card takes both, once the left one is
// pressed on it or it is touched, until the right one is pressed, something else is touched, or half a minute without use.
let stands = -1, held = false, unused = 0
const cards = () => [...main.children]
function mark() {
    const card = held ? bubble : cards()[stands], box = card?.getBoundingClientRect()
    ivx.look({dials: held, mark: box ? [box.x, box.y, box.width, box.height] : null,
              rest: box ? [stands, cards().length - 1 - stands] : null})
}
function hold(on) {
    clearTimeout(unused)
    if (on) unused = setTimeout(() => hold(false), 30000)
    if (on !== held && bubble) {
        const note = bubble.shadowRoot.querySelector(".content > .note:last-child")
        note.textContent = on ? "The dials: left, where you sit; right, how far she carries. Press left to save, right to leave." : note.said
    }
    held = on
    mark()
}
ivx.addEventListener("dial", ({detail: {dial, by}}) => {
    if (dial === "in" || dial === "out") {
        stands = dial === "out" ? -1 : by < 0 ? cards().length - 1 : 0
        return hold(false)
    }
    if (held) {
        hold(true)
        if (dial === "left") return by ? does.includes("bubble_here") && sit(sits + by * Step)
                                       : does.includes("bubble_here") && bubble.shadowRoot.querySelector(".here").click()
        return by ? carry((bubble.p?.bubble || 1) + by * Step) : hold(false)
    }
    if (dial === "right") stands = Math.max(0, Math.min(stands + by, cards().length - 1))
    else if (cards()[stands] === bubble) return hold(true)
    mark()
})
addEventListener("pointerdown", event => {
    const on = !!bubble && event.composedPath().includes(bubble)
    if (on || held) hold(on)
}, true)
document.addEventListener("visibilitychange", () => { if (document.hidden) { stands = -1; hold(false) } })

let drawn = 0
function made({tag, config, parts, words, icon, style: own = ""}, does) {
    const card = document.createElement(tag)
    card.setConfig(config || {})
    const at = card.shadowRoot, not = Object.keys(parts).filter(part => !does.includes(parts[part]))
    if (tag === "nina-settings-card") {
        if (!does.includes("look") && !does.includes("temperament")) not.push(".save")
        if (!does.includes("look")) words = {".sub": "when she keeps quiet"}
        else if (!does.includes("temperament")) words = {".sub": "her look, and when she keeps quiet"}
    }
    for (const [part, said] of Object.entries(words || {})) at.querySelector(part).textContent = said
    if (icon) at.querySelector(".icon ha-icon").setAttribute("icon", icon)     // Live's own is not in its drawings
    const style = document.createElement("style")
    style.textContent = own + not.map(part => `:is(${part}) { display: none !important; }`).join("\n")
    at.append(style)
    if (tag === "nina-bubble-card") {
        bubble = card
        const note = at.querySelector(".content > .note:last-child")
        note.said = note.textContent
        dot(card)
    }
    return card
}
async function draw() {
    const mine = ++drawn
    await import("./live/nina-icons.js")
    await import("./live/nina-cards.js")
    const state = await panel.call("", "/api/state").catch(() => null)
    if (mine !== drawn) return
    does = Array.isArray(state?.does) ? state.does : Before
    const there = state?.facts?.settings ? Cards.filter(({from, needs}) => from(state) && needs.every(one => does.includes(one))) : []
    // Just started, she answers before she has her settings: then again, until all that she has is there.
    if (!there.length) return void setTimeout(() => mine === drawn && ivx.available && draw(), 1000)
    bubble = null
    if (held) hold(false)
    main.replaceChildren(...there.map(card => made(card, does)))
}
// A card reads her state once, when it is made; so they are made when she is there, and again when something was missed.
panel.stream().addEventListener("up", draw)
// Live opens a card large by its icon; here the page is as high as its cards, and nothing is larger.
main.addEventListener("click", event => {
    if (event.composedPath().some(at => at.classList?.contains("icon"))) event.stopImmediatePropagation()
}, true)
