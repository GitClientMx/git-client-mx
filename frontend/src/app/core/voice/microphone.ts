import { WHISPER_RATE, hasSignal } from './wav';

/** Hoe lang een vooraf geopende microfoon openblijft als er niet mee wordt opgenomen. */
const WARM_MS = 8_000;

/** Hoe lang `start` hoogstens wacht tot er echt geluid binnenkomt; daarna begint de opname toch (een gedempte microfoon). */
const SIGNAL_TIMEOUT_MS = 800;

/** Hoe vaak we kijken of er geluid is. */
const POLL_MS = 10;

const CONSTRAINTS: MediaStreamConstraints = { audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } };

/** De vooraf geopende microfoon, of `null`. */
let warm: MediaStream | null = null;
/** De microfoon die nu wordt geopend omdat we hem vooraf willen, of `null`. */
let warming: Promise<MediaStream> | null = null;
let warmTimer: ReturnType<typeof setTimeout> | null = null;

/**
 * Eén opname met de microfoon.
 *
 * Een net geopende microfoon levert eerst digitale stilte (in de meting de eerste 150 ms van elke opname), dus wie meteen
 * na de klik begint te praten, mist zijn eerste woord. Daarom opent `warmUp` de microfoon alvast, bijvoorbeeld zodra de
 * muis op de knop komt, en wacht `start` bij een koude microfoon tot er echt geluid binnenkomt: pas dan begint de opname
 * en pas dan toont de knop dat hij luistert.
 */
export class Recording {

  private constructor(private readonly stream: MediaStream, private readonly recorder: MediaRecorder, private readonly chunks: Blob[]) {
  }

  /**
   * Opent de microfoon alvast, zodat een opname die even later begint meteen geluid heeft. Staat de microfoon na een korte
   * tijd nog niet in gebruik, dan gaat hij weer dicht. Een mislukking is stil: `start` meldt het zelf als het erop aankomt.
   */
  static warmUp(): void {

    if (warm !== null || warming !== null) {
      return;
    }

    const opening = navigator.mediaDevices.getUserMedia(CONSTRAINTS)
      .then((stream) => {
        warm = stream;
        warmTimer = setTimeout(cool, WARM_MS);

        return stream;
      })
      .finally(() => {
        warming = null;
      });

    warming = opening;
    opening.catch(() => undefined);
  }

  /** Vraagt de microfoon en begint op te nemen. Weigert met de fout van de browser (`NotAllowedError`, `NotFoundError`). */
  static async start(): Promise<Recording> {

    const stream = await takeStream();

    try {
      await waitForSignal(stream);
    } catch (error) {
      stop(stream);

      throw error;
    }

    const recorder = new MediaRecorder(stream);
    const chunks: Blob[] = [];

    recorder.addEventListener('dataavailable', (event) => chunks.push(event.data));
    recorder.start();

    return new Recording(stream, recorder, chunks);
  }

  /** Stopt en geeft de opname als mono samples van 16 kHz, zoals whisper ze wil. */
  async stop(): Promise<Float32Array> {

    const stopped = new Promise<void>((resolve) => this.recorder.addEventListener('stop', () => resolve(), { once: true }));

    if (this.recorder.state !== 'inactive') {
      this.recorder.stop();
    }

    await stopped;
    this.release();

    const data = await new Blob(this.chunks).arrayBuffer();
    // De context op 16 kHz laat decodeAudioData zelf resamplen.
    const context = new AudioContext({ sampleRate: WHISPER_RATE });

    try {
      const decoded = await context.decodeAudioData(data);

      return mixDown(decoded);
    } finally {
      await context.close();
    }
  }

  /** Gooit de opname weg. */
  cancel(): void {

    if (this.recorder.state !== 'inactive') {
      this.recorder.stop();
    }

    this.release();
  }

  private release(): void {

    stop(this.stream);
  }
}

/** De vooraf geopende microfoon als die nog leeft, anders een nieuwe. Een microfoon die nog opent, wordt afgewacht. */
async function takeStream(): Promise<MediaStream> {

  if (warming !== null) {
    try {
      await warming;
    } catch {
      // De nieuwe poging hieronder meldt de fout aan wie erom vraagt.
    }
  }

  if (warm !== null) {
    const stream = warm;

    warm = null;
    clearWarmTimer();

    if (stream.getAudioTracks().some((track) => track.readyState === 'live')) {
      return stream;
    }
  }

  return navigator.mediaDevices.getUserMedia(CONSTRAINTS);
}

/** Sluit de vooraf geopende microfoon. */
function cool(): void {

  clearWarmTimer();

  if (warm !== null) {
    stop(warm);
    warm = null;
  }
}

function clearWarmTimer(): void {

  if (warmTimer !== null) {
    clearTimeout(warmTimer);
    warmTimer = null;
  }
}

function stop(stream: MediaStream): void {

  stream.getTracks().forEach((track) => track.stop());
}

/**
 * Wacht tot er echt geluid in de stream zit. Een microfoon die al even open is, heeft het meteen; een net geopende pas
 * na de digitale stilte van het begin. Na `SIGNAL_TIMEOUT_MS` gaat het toch door, voor een microfoon die gedempt is.
 */
async function waitForSignal(stream: MediaStream): Promise<void> {

  const context = new AudioContext();

  try {
    if (context.state !== 'running') {
      await context.resume().catch(() => undefined);
    }

    // Zonder draaiende context komt er nooit iets binnen; wachten heeft dan geen zin.
    if (context.state !== 'running') {
      return;
    }

    const analyser = context.createAnalyser();
    const samples = new Float32Array(analyser.fftSize);
    const deadline = Date.now() + SIGNAL_TIMEOUT_MS;

    context.createMediaStreamSource(stream).connect(analyser);

    while (Date.now() < deadline) {
      analyser.getFloatTimeDomainData(samples);

      if (hasSignal(samples)) {
        return;
      }

      await new Promise<void>((resolve) => setTimeout(resolve, POLL_MS));
    }
  } finally {
    await context.close();
  }
}

function mixDown(buffer: AudioBuffer): Float32Array {

  if (buffer.numberOfChannels === 1) {
    return buffer.getChannelData(0);
  }

  const mixed = new Float32Array(buffer.length);

  for (let channel = 0; channel < buffer.numberOfChannels; channel++) {
    const data = buffer.getChannelData(channel);

    for (let i = 0; i < data.length; i++) {
      mixed[i] += data[i] / buffer.numberOfChannels;
    }
  }

  return mixed;
}
