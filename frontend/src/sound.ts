// FR-6 / DEV-012 (S14): a short bell when a pill starts waiting for the user, so an agent is never left
// idle while you look away. Synthesized with Web Audio (no sound files, no dependencies). An AudioContext
// keeps an audio thread alive, so each ding gets its own context that is closed once the sound has faded:
// nothing runs between dings.

const PARTIALS: Array<[ratio: number, gain: number, decay: number]> = [
  [1, 1, 1.5], // A5 fundamental, the long ring
  [2.76, 0.4, 0.7], // the inharmonic partials that make it sound like a bell, not a beep
  [5.4, 0.18, 0.35],
  [8.93, 0.08, 0.18],
];
const FUNDAMENTAL_HZ = 880;
const VOLUME = 0.16;
const MIN_GAP_MS = 1500; // several pills raising attention at once still ding once

let lastDing = 0;

export function playAttentionBell(): void {
  const now = Date.now();
  if (now - lastDing < MIN_GAP_MS) return;
  lastDing = now;

  const Ctx = window.AudioContext;
  if (!Ctx) return;
  let ctx: AudioContext;
  try {
    ctx = new Ctx();
  } catch {
    return;
  }
  void ctx.resume().catch(() => undefined);

  const t0 = ctx.currentTime + 0.01;
  const out = ctx.createGain();
  out.gain.value = VOLUME;
  out.connect(ctx.destination);

  let longest = 0;
  for (const [ratio, gain, decay] of PARTIALS) {
    const osc = ctx.createOscillator();
    osc.type = "sine";
    osc.frequency.value = FUNDAMENTAL_HZ * ratio;
    const env = ctx.createGain();
    env.gain.setValueAtTime(0.0001, t0);
    env.gain.exponentialRampToValueAtTime(gain, t0 + 0.004);
    env.gain.exponentialRampToValueAtTime(0.0001, t0 + decay);
    osc.connect(env).connect(out);
    osc.start(t0);
    osc.stop(t0 + decay + 0.05);
    longest = Math.max(longest, decay);
  }
  window.setTimeout(() => void ctx.close().catch(() => undefined), (longest + 0.3) * 1000);
}
