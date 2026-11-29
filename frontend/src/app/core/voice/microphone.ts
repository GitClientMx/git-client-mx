import { WHISPER_RATE } from './wav';

/** Eén opname met de microfoon. */
export class Recording {

  private constructor(private readonly stream: MediaStream, private readonly recorder: MediaRecorder, private readonly chunks: Blob[]) {
  }

  /** Vraagt de microfoon en begint op te nemen. Weigert met de fout van de browser (`NotAllowedError`, `NotFoundError`). */
  static async start(): Promise<Recording> {

    const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } });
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

    this.stream.getTracks().forEach((track) => track.stop());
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
