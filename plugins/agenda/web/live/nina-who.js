// nina-who.js: who listens, speaks, acts and is written to on her screens: the persona here now, by its name as said
// (nina-controller, 2026-12-18: "Elio active: none of these say Nina"); Nina when none. The app and the product stay
// "Nina" (page titles, her setup, "Nina is running", the card registry's names). No imports: every page may use it.
//
//   who(h)           the name now (h: the hub, window.__ninaHub): its personas once known, else the name kept from
//                    her last run (her app's NinaApp.who, this browser's nina.who), else Nina
//   isHerName(t, h)  a transcript that is only a name of hers now (the persona here: said, name, names; or Nina)
//   told(name)       the hub: who is here now; kept (her app's start screen, this browser), the CSS variable
//                    --nina-who (a quoted string, for content:), and the "nina-who" event when it changed
//   follow(el, f)    f(name) now and at each change while el is in the page (a card's fixed words)
export const NINA = "Nina";

const here = (h) => { const ps = h?.personas; return ps?.list?.find((x) => x.name === ps.active) || null; };

export function who(h = globalThis.__ninaHub) {
  const p = here(h);
  if (p) return (p.stands_in && p.said) || NINA;
  try { return globalThis.NinaApp?.who?.() || globalThis.localStorage?.getItem("nina.who") || NINA; } catch { return NINA; }
}

export function isHerName(text, h = globalThis.__ninaHub) {
  const p = here(h);
  const names = [NINA, p?.said, p?.name, ...(p?.names || [])].filter(Boolean).map((s) => String(s).toLowerCase());
  const w = String(text || "").replace(/^[\s\p{P}]+|[\s\p{P}]+$/gu, "").toLowerCase();
  return !!w && names.includes(w);
}

export function told(name) {
  if (!name || globalThis.__ninaWho === name) return;
  globalThis.__ninaWho = name;
  try { globalThis.localStorage?.setItem("nina.who", name); } catch { /* a private window */ }
  try { globalThis.NinaApp?.keepWho?.(name); } catch { /* an older app */ }
  globalThis.document?.documentElement?.style.setProperty("--nina-who", JSON.stringify(name));
  globalThis.dispatchEvent?.(new CustomEvent("nina-who", { detail: name }));
}

export function follow(el, f) {
  f(who());
  const on = (e) => {
    if (el.isConnected) el.__whoSeen = true;
    else if (el.__whoSeen) { globalThis.removeEventListener("nina-who", on); return; } // the card is gone
    f(e.detail);
  };
  globalThis.addEventListener?.("nina-who", on);
}
