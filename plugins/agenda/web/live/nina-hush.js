// nina-hush.js (acasa ha-ui, 2026-12-05): what a screen plays stops while the person and she talk, and goes on when
// she sleeps. The maintainer: "When we detect the wake word, we just stop output sound from any source. Then we can
// call continue playing, and it will continue if needed." Her panel's events (fsttm-live 2fbe100): hush {why} when her
// name is heard (or, awake, words meant for her open), continue {why} when she sleeps again or the person asks to go
// on. This replaced the duck (the videos at a quarter of their volume under her voice and the person's).
//
// A keeper remembers what it paused at hush and, at continue, plays again only that, and only what the person left
// alone meanwhile (paused, played, skipped or closed it: touched) and what is still there (alive). Idempotent: a
// second hush pauses nothing more, a continue with nothing held plays nothing. No timer of its own: only the continue
// event resumes. Nothing here needs Home Assistant (her app's WebView runs it too); her own voice is never a player.
//
//   const k = hushKeeper();
//   k.hush([{ key, playing: () => bool, pause(), play(), alive: () => bool }, ...])   // null entries are skipped
//   k.touched(key)   the person did something to it: not resumed
//   k.holds(key)     paused by the hush, still to be resumed (its sound still counts as the screen's program)
//   k.continue()     the held ones that are alive played again; how many
export function hushKeeper() {
  let held = null; // key → player, from hush to continue
  return {
    hush(players) {
      if (held) return 0;
      held = new Map();
      for (const p of players || []) {
        if (!p || held.has(p.key) || !p.playing()) continue;
        held.set(p.key, p);
        p.pause();
      }
      return held.size;
    },
    touched(key) { held?.delete(key); },
    holds(key) { return !!held?.has(key); },
    get on() { return held !== null; },
    continue() {
      const h = held;
      held = null;
      let n = 0;
      for (const p of h?.values() || []) if (!p.alive || p.alive()) { p.play(); n++; }
      return n;
    },
  };
}

// youTube is a stage's YouTube player as a keeper's player (its commands by postMessage, enablejsapi).
export const youTube = (key, cmd, playing, alive) => ({ key, playing, alive, pause: () => cmd("pauseVideo"), play: () => cmd("playVideo") });

// mediaElements are the <video> and <audio> elements under root, as a keeper k's players: once paused by the hush,
// played or given another source by anyone but the keeper, it is touched.
export const mediaElements = (root, k) => [...(root?.querySelectorAll?.("video, audio") || [])].map((el) => ({
  key: el, playing: () => !el.paused && !el.ended, alive: () => el.isConnected !== false,
  pause() {
    el.pause();
    const t = () => { k.touched(el); for (const e of ["play", "emptied"]) el.removeEventListener(e, t); };
    for (const e of ["play", "emptied"]) el.addEventListener(e, t);
    this.untouch = t;
  },
  play() { this.untouch?.(); el.play?.()?.catch?.(() => {}); },
}));
