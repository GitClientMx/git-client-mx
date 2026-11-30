/** De samplefrequentie die whisper verwacht. */
export const WHISPER_RATE = 16_000;

/** Onder dit niveau (piek, 0 tot 1) is een opname stilte: dan sturen we hem niet naar whisper, dat gaat dan tekst verzinnen. */
export const SILENCE_PEAK = 0.01;

/** Of de opname alleen stilte of ruis is. */
export function isSilent(samples: Float32Array): boolean {

  for (const sample of samples) {
    if (Math.abs(sample) >= SILENCE_PEAK) {
      return false;
    }
  }

  return true;
}

/**
 * Of er in deze samples iets anders dan exacte nul staat. De eerste buffers van een net geopende microfoon zijn digitale
 * stilte (in de meting ruim 150 ms); een open microfoon in een stille kamer is dat nooit, want die ruist altijd een beetje.
 */
export function hasSignal(samples: Float32Array): boolean {

  for (const sample of samples) {
    if (sample !== 0) {
      return true;
    }
  }

  return false;
}

/** Zet samples (-1 tot 1) om in een mono WAV-bestand van 16 bit PCM. */
export function encodeWav(samples: Float32Array, sampleRate: number = WHISPER_RATE): Uint8Array {

  const bytes = new Uint8Array(44 + samples.length * 2);
  const view = new DataView(bytes.buffer);
  const text = (offset: number, value: string): void => {
    for (let i = 0; i < value.length; i++) {
      view.setUint8(offset + i, value.charCodeAt(i));
    }
  };

  text(0, 'RIFF');
  view.setUint32(4, 36 + samples.length * 2, true);
  text(8, 'WAVE');
  text(12, 'fmt ');
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  text(36, 'data');
  view.setUint32(40, samples.length * 2, true);

  samples.forEach((sample, i) => {
    const clamped = Math.max(-1, Math.min(1, sample));

    view.setInt16(44 + i * 2, clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff, true);
  });

  return bytes;
}

/** Base64 van bytes, in stukken: één `String.fromCharCode` met miljoenen argumenten loopt vast. */
export function toBase64(bytes: Uint8Array): string {

  const chunk = 0x8000;
  let binary = '';

  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }

  return btoa(binary);
}
