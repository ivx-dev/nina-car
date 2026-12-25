// Nina's settings: the cards of Nina Live's settings page (live/, NOTICE) in its order, over her node in the car (/-/nina.js).
// Her state says what there is: a card is here when she sends the part it is drawn from (`from`), and a piece of it when
// she does what it asks for: `does`, the names of the actions and preferences that she takes in this car. So this page
// needs no change when she learns one. `needs`: what a card is nothing without; `parts`: a piece of it, and its action.
const Cards = [
    {tag: "nina-plugins-card", from: () => true, needs: [], parts: {
        ".plugsw": "plugin_enable", ".pl:not([data-car]) :is(button:not(.conf), select)": "plugin_install", ".mk button": "plugin_market_remove",
        ".add, .add + .note, h4:has(+ .mks:empty)": "plugin_market_add", ".refresh": "plugin_market_update"}},
    {tag: "nina-persona-card", from: s => s.facts?.personas, needs: ["persona"], icon: "mdi:account-multiple", parts: {
        ".row:has(.pvoice)": "persona_voice", ".row:has(.hold)": "persona_hold", ".attire-row": "persona_attire"}},
    {tag: "nina-settings-card", from: s => s.facts?.settings, needs: [], parts: {
        ".row:has(.persona)": "look", ".wake": "wake_word", ".noisef": "noise_filter", ".row:has(.dndw)": "dnd",
        ".dndspans, .row:has(.dndadd)": "dnd_spans", ".row:has(.greetw)": "greet",
        ".row:has(input[type=range]), .reset, .content > .note:last-child": "temperament"}},
    // Her voice in a car, and not the music: the car's sound is its own.
    {tag: "nina-bubble-card", from: s => s.prefs?.bubble, needs: ["bubble"], config: {room: 2.5}, parts: {
        ".minus": "quieter", ".plus": "louder", ".hear": "sample", ".row:has(.d)": "bubble_here", ".reset": "bubble_reset"},
        // Live's words; after them the car's dials, which Live does not have.
        after: "The dials: left, where you sit; right, how far she carries. Press left to save, right to leave.",
        style: ".plan { width: auto !important; height: 190px; margin: 0 auto; } .dials.held { color: var(--accent, #d97757); }"},     // beside it the page is dragged,
    // Without a task runner Live's card says so in its one line: here a card is shown for what she answers for, so it is not.
    {tag: "nina-models-card", from: s => s.facts?.settings?.task_models, needs: [], parts: {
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
    bubble?.shadowRoot.querySelector(".dials")?.classList.toggle("held", on)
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

// The Plugins card lists what Nina says of herself; the car's own plugins are IVI Core's to say. Both stand in the one card, the
// car's in the fields that Live has for an installed one, under Live's branches (its marketplace's words).
const Branches = [
    {name: "persons", title: "Persons", description: "who stands in for her"},
    {name: "skills", title: "Skills", description: "what she knows to do", groups: [{name: "home", title: "Home"}, {name: "office", title: "Office"}]},
    {name: "services", title: "Services", description: "what she reaches outside",
     groups: [{name: "google", title: "Google"}, {name: "messaging", title: "Messaging"}, {name: "information", title: "Information"}]},
    {name: "management", title: "Management", description: "the devices and machines she runs",
     groups: [{name: "devices", title: "Devices"}, {name: "machines", title: "Machines"}]},
]
const Down = {stopped: "It does not run.", failed: "It has failed.", "not answering": "It does not answer."}
let list = null, car = [], hers
const again = new Set()       // the car's, asked to restart: it is said in the row until what is so now can be asked for
const ofCar = name => car.find(one => one.name === name)
function joined(market) {
    const others = of => (of || []).filter(one => !ofCar(one.name))
    return {...market, categories: market?.categories?.length ? market.categories : Branches,
        available: [...others(market?.available), ...car.map(({name, about, category}) => ({name, description: about, category, installed: true}))],
        installed: [...others(market?.installed), ...car.map(({name, version, state, why}) =>
            ({name, identity: name, version, state: again.has(name) ? "restarting" : state, off: state === "off", error: state in Down && !again.has(name) ? why || Down[state] : ""}))]}
}
function plugins(card) {
    const take = card.take, act = card.act
    list = card
    card.take = market => {
        hers = market
        take.call(card, joined(market))
        for (const row of card.shadowRoot.querySelectorAll(".pl")) {
            const one = ofCar(row.querySelector("b").textContent)
            if (!one) continue
            row.dataset.car = ""      // it came with the car: there is nothing to install, and it has no switch
            for (const button of row.querySelectorAll(".plugsw, select, button:not(.conf)"))
                if (button.textContent !== "Restart" || !one.process || again.has(one.name)) button.remove()
            if (!one.why || one.state in Down || again.has(one.name)) continue
            const why = document.createElement("div")      // it runs, so Live's own line for that is not for it
            why.className = "why"
            why.style.color = "#f3a39b"
            why.textContent = one.why
            row.querySelector(".what").append(why)
        }
    }
    card.act = async (action, name, wait) => {
        if (action !== "plugin_restart" || !ofCar(name)) return act.call(card, action, name, wait)
        const msg = card.shadowRoot.querySelector(".msg")
        msg.textContent = wait
        again.add(name)
        card.take(hers)
        const {done} = await ivx.call(action, {name}).catch(() => ({}))
        msg.textContent = done ? "" : `${name} was not restarted`
        if (done) await new Promise(over => setTimeout(over, 2000))     // it is back sooner than an eye sees it go
        again.delete(name)
        await look()
        list?.take(hers)
    }
}
// Configure leads to the element of this name; a car plugin's card of settings is beside this page, and the car goes there.
function signs() {
    for (const {name, settings} of car) {
        const id = "config-" + name, there = document.getElementById(id)
        if (settings && name !== "settings" && !there) {
            const sign = document.createElement("i")
            sign.id = id
            sign.hidden = true
            sign.scrollIntoView = () => ivx.call("plugin_configure", {name}).catch(() => {})
            document.body.append(sign)
        } else if (!settings) there?.remove()
    }
}
async function look() {
    const now = (await ivx.call("plugins").catch(() => ({}))).plugins
    if (!now || JSON.stringify(now) === JSON.stringify(car)) return
    car = now
    signs()
    list?.take(hers)
}
setInterval(() => document.hidden || look(), 2000)
document.addEventListener("visibilitychange", () => document.hidden || look())

let drawn = 0
function made({tag, config, parts, words, after, icon, style: own = ""}, does) {
    const card = document.createElement(tag)
    card.setConfig(config || {})
    const at = card.shadowRoot, not = Object.keys(parts).filter(part => !does.includes(parts[part]))
    // Live's titles as Live has them: what she does not do here is left out, and the title stays.
    if (tag === "nina-settings-card" && !does.includes("look") && !does.includes("temperament")) not.push(".save")
    for (const [part, said] of Object.entries(words || {})) at.querySelector(part).textContent = said
    if (after) {
        const note = document.createElement("div")
        note.className = "note dials"
        note.textContent = after
        at.querySelector(".content").append(note)
    }
    if (icon) at.querySelector(".icon ha-icon").setAttribute("icon", icon)     // Live's own is not in its drawings
    const style = document.createElement("style")
    style.textContent = own + not.map(part => `:is(${part}) { display: none !important; }`).join("\n")
    at.append(style)
    if (tag === "nina-plugins-card") plugins(card)
    if (tag === "nina-bubble-card") {
        bubble = card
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
    await look()
    if (mine !== drawn) return
    if (held) hold(false)
    main.replaceChildren(...there.map(card => made(card, does)))
}
// A card reads her state once, when it is made; so they are made when she is there, and again when something was missed.
panel.stream().addEventListener("up", draw)
// Live opens a card large by its icon; here the page is as high as its cards, and nothing is larger.
main.addEventListener("click", event => {
    if (event.composedPath().some(at => at.classList?.contains("icon"))) event.stopImmediatePropagation()
}, true)
