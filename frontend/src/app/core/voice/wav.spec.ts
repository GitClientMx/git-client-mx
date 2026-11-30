import { SILENCE_PEAK, encodeWav, hasSignal, isSilent, toBase64 } from './wav';

describe('wav', () => {

  it('maakt een geldige kop van 44 bytes voor mono 16 bit', () => {
    const wav = encodeWav(new Float32Array([0, 0.5, -0.5]), 16_000);
    const view = new DataView(wav.buffer);
    const text = (at: number): string => String.fromCharCode(...wav.subarray(at, at + 4));

    expect(wav.length).toBe(44 + 6);
    expect([text(0), text(8), text(12), text(36)]).toEqual(['RIFF', 'WAVE', 'fmt ', 'data']);
    expect(view.getUint32(4, true)).toBe(36 + 6);
    expect(view.getUint16(20, true)).toBe(1);
    expect(view.getUint16(22, true)).toBe(1);
    expect(view.getUint32(24, true)).toBe(16_000);
    expect(view.getUint16(34, true)).toBe(16);
    expect(view.getUint32(40, true)).toBe(6);
  });

  it('zet samples om naar 16 bit en kapt te harde af', () => {
    const wav = encodeWav(new Float32Array([1, -1, 2, -2, 0]));
    const view = new DataView(wav.buffer);
    const samples = [0, 1, 2, 3, 4].map((i) => view.getInt16(44 + i * 2, true));

    expect(samples).toEqual([32767, -32768, 32767, -32768, 0]);
  });

  it('ziet stilte en zachte ruis als stilte', () => {
    expect(isSilent(new Float32Array(100))).toBe(true);
    expect(isSilent(new Float32Array([0.001, -0.002]))).toBe(true);
    expect(isSilent(new Float32Array([0, SILENCE_PEAK * 2]))).toBe(false);
    expect(isSilent(new Float32Array([0, -0.3]))).toBe(false);
  });

  it('onderscheidt digitale stilte van een open microfoon die zachtjes ruist', () => {
    expect(hasSignal(new Float32Array(2048))).toBe(false);
    expect(hasSignal(new Float32Array(0))).toBe(false);
    expect(hasSignal(new Float32Array([0, 0, 1e-6]))).toBe(true);
    expect(hasSignal(new Float32Array([-0.0001, 0]))).toBe(true);
  });

  it('geeft base64 terug, ook van een grote opname', () => {
    expect(toBase64(new Uint8Array([72, 105]))).toBe('SGk=');

    const big = new Uint8Array(200_000).fill(65);
    const decoded = atob(toBase64(big));

    expect(decoded.length).toBe(200_000);
    expect(decoded.startsWith('AAAA')).toBe(true);
  });
});
