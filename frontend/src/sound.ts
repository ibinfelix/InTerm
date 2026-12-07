// FR-6 / DEV-012: a short notification tone when a pill starts waiting for the user, so an agent is never
// left idle while you look away. Six tones, chosen in Options (approved 2026-12-07 after five listening rounds).
// Synthesized with Web Audio (no sound files, no dependencies). Depth comes from partials that decay
// separately, real bar/tube spectra, slow beating doublets, an FM tine at the strike and mallet noise. It's
// played dry and close, with a narrow stereo image and only a touch of a short room: never "big".
// An AudioContext keeps an audio thread alive, so each tone gets its own context, closed once it has
// faded: nothing runs between tones.

export type AttentionTone = "falling-third" | "doorbell" | "descending-trio" | "marimba-roll" | "pure-tap" | "small-bell";

export const DEFAULT_TONE: AttentionTone = "pure-tap";

// Options lists them in this order. Falling intervals read as "finished", the others as "needs you".
export const TONES: ReadonlyArray<{ id: AttentionTone; label: string }> = [
  { id: "pure-tap", label: "Pure tap" },
  { id: "marimba-roll", label: "Marimba roll" },
  { id: "small-bell", label: "Small bell" },
  { id: "falling-third", label: "Falling third" },
  { id: "descending-trio", label: "Descending trio" },
  { id: "doorbell", label: "Doorbell" },
];

type Voice = {
  partials: Array<[ratio: number, level: number, decayMul: number, cents: number]>;
  fm?: { ratio: number; index: number; decay: number }; // tine: a modulator whose depth falls fast
  click?: { level: number; band: number; q: number; dur: number }; // mallet: a short band-passed noise burst
};

const VOICES: Record<string, Voice> = {
  tine: { // electric-piano tine
    partials: [[1, 1, 1, -3], [1, 0.8, 1, 3], [2, 0.18, 0.45, 0], [3, 0.06, 0.25, 0]],
    fm: { ratio: 14, index: 1.1, decay: 0.07 },
    click: { level: 0.05, band: 4, q: 1.5, dur: 0.01 },
  },
  tube: { // struck tube / doorbell bar: free-bar modes, shimmer doublet
    partials: [[1, 1, 1, 0], [1, 0.45, 1.1, 2.5], [2.76, 0.32, 0.42, 0], [5.4, 0.12, 0.22, 0], [8.93, 0.05, 0.12, 0]],
    click: { level: 0.08, band: 6, q: 2, dur: 0.012 },
  },
  celesta: { // celesta / music box
    partials: [[1, 1, 1, -2], [1, 0.6, 1, 3], [4, 0.14, 0.18, 0], [2, 0.08, 0.4, 0]],
    fm: { ratio: 3.5, index: 0.6, decay: 0.05 },
    click: { level: 0.06, band: 5, q: 2, dur: 0.008 },
  },
  marimba: { // rosewood bar: tuned 4th and 10th modes, woody mallet
    partials: [[1, 1, 1, 0], [1, 0.3, 1, 4], [3.93, 0.35, 0.22, 0], [9.2, 0.08, 0.07, 0]],
    click: { level: 0.35, band: 2, q: 3, dur: 0.016 },
  },
  pure: { // clean glassy tap
    partials: [[1, 1, 1, -2.5], [1, 0.75, 1, 2.5], [2, 0.12, 0.4, 0], [3.01, 0.03, 0.2, 0]],
    fm: { ratio: 7, index: 0.35, decay: 0.04 },
    click: { level: 0.03, band: 6, q: 1, dur: 0.006 },
  },
  glock: { // glockenspiel bar
    partials: [[1, 1, 1, -1.5], [1, 0.5, 1, 1.5], [2.76, 0.22, 0.3, 0], [5.4, 0.07, 0.14, 0]],
    click: { level: 0.06, band: 2.5, q: 2, dur: 0.006 },
  },
};

const C5 = 523.25, E5 = 659.25, C6 = 1046.5, E6 = 1318.5, G6 = 1568, C7 = 2093;

// notes: [Hz, start s, ring s, velocity]; the last note always rings long. room: wet level of the short room.
const TONE_DEFS: Record<AttentionTone, { voice: string; room: number; vol: number; notes: Array<[number, number, number, number]> }> = {
  "falling-third": { voice: "tine", room: 0.25, vol: 0.5, notes: [[E6, 0, 0.5, 0.9], [C6, 0.17, 1.4, 0.85]] },
  doorbell: { voice: "tube", room: 0.35, vol: 0.26, notes: [[E5, 0, 1, 0.9], [C5, 0.3, 1.8, 0.9]] },
  "descending-trio": { voice: "celesta", room: 0.3, vol: 0.45, notes: [[G6, 0, 0.4, 0.85], [E6, 0.1, 0.45, 0.85], [C6, 0.2, 1.3, 0.9]] },
  "marimba-roll": { voice: "marimba", room: 0.22, vol: 0.55, notes: [[C6, 0, 0.3, 0.7], [C6, 0.065, 0.3, 0.75], [C6, 0.13, 0.3, 0.8], [C6, 0.195, 1.1, 1]] },
  "pure-tap": { voice: "pure", room: 0.28, vol: 0.55, notes: [[E6, 0, 0.28, 0.85], [E6, 0.09, 1.2, 0.9]] },
  "small-bell": { voice: "glock", room: 0.3, vol: 0.38, notes: [[C7, 0, 1.2, 1]] },
};

const ROOM = 0.15; // approved mix: room 15 %, volume 50 %
const VOLUME = 0.5;
const MIN_GAP_MS = 1500; // several pills raising attention at once still sound once

let lastPlayed = 0;

export function isAttentionTone(v: unknown): v is AttentionTone {
  return typeof v === "string" && v in TONE_DEFS;
}

/** Plays the tone. `preview` (Options) skips the de-duplication gap. */
export function playAttentionBell(tone: AttentionTone = DEFAULT_TONE, preview = false): void {
  const now = Date.now();
  if (!preview && now - lastPlayed < MIN_GAP_MS) return;
  lastPlayed = now;
  const def = TONE_DEFS[tone] ?? TONE_DEFS[DEFAULT_TONE];

  const Ctx = window.AudioContext;
  if (!Ctx) return;
  let ctx: AudioContext;
  try {
    ctx = new Ctx();
  } catch {
    return;
  }
  void ctx.resume().catch(() => undefined);

  const t0 = ctx.currentTime + 0.02;
  const master = ctx.createGain();
  master.gain.value = def.vol * VOLUME;
  master.connect(ctx.destination);
  const bus = ctx.createGain();
  bus.connect(master);
  const room = makeRoom(ctx, 0.45);
  const wet = ctx.createGain();
  wet.gain.value = def.room * ROOM;
  bus.connect(room.input);
  room.output.connect(wet).connect(master);

  let longest = 0;
  for (const [hz, start, ring, vel] of def.notes) {
    strike(ctx, bus, VOICES[def.voice], hz, t0 + start, ring, vel);
    longest = Math.max(longest, start + ring);
  }
  window.setTimeout(() => void ctx.close().catch(() => undefined), (longest + 0.7) * 1000);
}

// A short, soft room: stereo noise with a steep decay (no sample file).
function makeRoom(ctx: AudioContext, seconds: number): { input: AudioNode; output: AudioNode } {
  const rate = ctx.sampleRate;
  const len = Math.floor(rate * seconds);
  const pre = Math.floor(rate * 0.012);
  const ir = ctx.createBuffer(2, len, rate);
  for (let ch = 0; ch < 2; ch++) {
    const d = ir.getChannelData(ch);
    for (let n = pre; n < len; n++) d[n] = (Math.random() * 2 - 1) * Math.pow(1 - (n - pre) / (len - pre), 4);
  }
  const conv = ctx.createConvolver();
  conv.buffer = ir;
  const damp = ctx.createBiquadFilter();
  damp.type = "lowpass";
  damp.frequency.value = 4000;
  conv.connect(damp);
  return { input: conv, output: damp };
}

function strike(ctx: AudioContext, bus: AudioNode, v: Voice, hz: number, t: number, ring: number, vel: number): void {
  for (const [ratio, level, decayMul, cents] of v.partials) {
    const f = hz * ratio;
    if (f > 16000) continue;
    const osc = ctx.createOscillator();
    osc.frequency.value = f;
    osc.detune.value = cents;
    if (v.fm) {
      const mod = ctx.createOscillator();
      const depth = ctx.createGain();
      mod.frequency.value = f * v.fm.ratio;
      depth.gain.setValueAtTime(f * v.fm.index * vel, t);
      depth.gain.exponentialRampToValueAtTime(0.01, t + v.fm.decay);
      mod.connect(depth).connect(osc.frequency);
      mod.start(t);
      mod.stop(t + v.fm.decay + 0.05);
    }
    const end = t + ring * decayMul;
    const env = ctx.createGain();
    env.gain.setValueAtTime(0.0001, t);
    env.gain.exponentialRampToValueAtTime(level * vel, t + 0.004);
    env.gain.exponentialRampToValueAtTime(0.0001, end);
    const pan = ctx.createStereoPanner();
    pan.pan.value = Math.max(-0.2, Math.min(0.2, cents / 30));
    osc.connect(env).connect(pan).connect(bus);
    osc.start(t);
    osc.stop(end + 0.05);
  }
  if (v.click) {
    const c = v.click;
    const len = Math.floor(ctx.sampleRate * (c.dur + 0.02));
    const buf = ctx.createBuffer(1, len, ctx.sampleRate);
    const d = buf.getChannelData(0);
    for (let n = 0; n < len; n++) d[n] = Math.random() * 2 - 1;
    const src = ctx.createBufferSource();
    src.buffer = buf;
    const bp = ctx.createBiquadFilter();
    bp.type = "bandpass";
    bp.frequency.value = Math.min(hz * c.band, 12000);
    bp.Q.value = c.q;
    const g = ctx.createGain();
    g.gain.setValueAtTime(c.level * vel, t);
    g.gain.exponentialRampToValueAtTime(0.0001, t + c.dur);
    src.connect(bp).connect(g).connect(bus);
    src.start(t);
  }
}
