// The sound of a voice call to an agent beside the voice itself: how loud it is,
// for the ring around the agent, and the two short sounds.

let analyser = null, wave = null;

/** Listens to what node plays; it changes nothing of it. */
export function meter(ctx, node) {
  if (!ctx.createAnalyser) return;
  analyser = ctx.createAnalyser();
  analyser.fftSize = 1024;
  wave = new Float32Array(analyser.fftSize);
  node.connect(analyser);
}

/** How loud the page sounds now, 0 to 1. */
export function loudness() {
  if (!analyser) return 0;
  analyser.getFloatTimeDomainData(wave);
  return Math.sqrt(wave.reduce((sum, x) => sum + x * x, 0) / wave.length);
}

/** Two notes up when the call is through ('on'), two down when the front desk is back. */
export function chime(ctx, kind) {
  if (!ctx?.createOscillator || ctx.state !== 'running') return;
  (kind === 'on' ? [587, 880] : [880, 587]).forEach((hz, i) => {
    const tone = ctx.createOscillator(), gain = ctx.createGain(), at = ctx.currentTime + 0.02 + i * 0.11;
    tone.frequency.value = hz;
    gain.gain.setValueAtTime(0, at);
    gain.gain.linearRampToValueAtTime(0.12, at + 0.015);
    gain.gain.exponentialRampToValueAtTime(0.0005, at + 0.2);
    tone.connect(gain).connect(ctx.destination);
    tone.start(at);
    tone.stop(at + 0.22);
  });
}
