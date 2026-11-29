import { Injectable, computed, inject, signal } from '@angular/core';

import { Recording } from '../voice/microphone';
import { encodeWav, isSilent, toBase64 } from '../voice/wav';
import { toAppError } from '../wails/app-error';
import { Backend, VoiceStatus } from '../wails/backend';
import { describeError } from '../wails/error-messages';

/** Een opname langer dan dit stopt vanzelf: de backend neemt hooguit bijna vijf minuten aan. */
export const MAX_RECORDING_MS = 240_000;

/** Hoe vaak de voortgang van het installeren wordt opgehaald. */
const POLL_MS = 500;

/** Wat dicteren op dit moment doet. */
export type DictationState = 'idle' | 'recording' | 'transcribing' | 'installing';

/**
 * Dicteren: een opname met de microfoon, op de machine zelf omgezet in tekst door whisper. Er is
 * er één tegelijk; wie de opname startte (`owner`) krijgt de tekst.
 */
@Injectable({ providedIn: 'root' })
export class DictationStore {

  private readonly backend = inject(Backend);

  private readonly statusState = signal<VoiceStatus | null>(null);
  private readonly stateState = signal<DictationState>('idle');
  private readonly errorState = signal<string | null>(null);
  private readonly ownerState = signal<object | null>(null);

  private recording: Recording | null = null;
  private limit: ReturnType<typeof setTimeout> | null = null;
  private deliver: ((text: string) => void) | null = null;

  /** Of dit kan (Windows, met venster) en of het geïnstalleerd is; `null` tot het geladen is. */
  readonly status = this.statusState.asReadonly();
  readonly state = this.stateState.asReadonly();
  /** De melding van de laatste poging, of `null`. */
  readonly error = this.errorState.asReadonly();
  /** Wie nu opneemt of transcribeert. */
  readonly owner = this.ownerState.asReadonly();
  /** Of de knop getoond hoort te worden. */
  readonly supported = computed(() => this.statusState()?.supported === true);
  /** Hoever het installeren is, van 0 tot 100. */
  readonly percent = computed(() => {
    const status = this.statusState();

    return status === null || status.total === 0 ? 0 : Math.min(100, Math.floor((status.done / status.total) * 100));
  });

  /** Laadt de status (opnieuw). */
  async load(): Promise<void> {

    try {
      this.statusState.set(await this.backend.voiceStatus());
    } catch {
      // Zonder status is er geen knop; de rest van de app werkt gewoon.
    }
  }

  /** Haalt de spraakherkenning op; de voortgang staat in `percent`. */
  async install(): Promise<void> {

    if (this.stateState() !== 'idle') {
      return;
    }

    this.errorState.set(null);
    this.stateState.set('installing');

    const timer = setInterval(() => void this.load(), POLL_MS);

    try {
      await this.backend.installVoice();
    } catch (error) {
      this.errorState.set(describeError(toAppError(error)));
    } finally {
      clearInterval(timer);
      this.stateState.set('idle');
      await this.load();
    }
  }

  /**
   * Begint met opnemen voor `owner`, of stopt en geeft de tekst aan `deliver`. Een andere eigenaar
   * kan er niet tussen komen.
   */
  async toggle(owner: object, deliver: (text: string) => void): Promise<void> {

    const state = this.stateState();

    if (state === 'recording' && this.ownerState() === owner) {
      await this.finish();

      return;
    }

    if (state !== 'idle') {
      return;
    }

    this.errorState.set(null);

    try {
      this.recording = await Recording.start();
    } catch (error) {
      this.errorState.set(microphoneProblem(error));

      return;
    }

    this.deliver = deliver;
    this.ownerState.set(owner);
    this.stateState.set('recording');
    this.limit = setTimeout(() => void this.finish(), MAX_RECORDING_MS);
  }

  /** Gooit een lopende opname weg, zonder tekst. */
  cancel(): void {

    this.clearLimit();
    this.recording?.cancel();
    this.reset();
  }

  /** Haalt de melding weg. */
  dismissError(): void {

    this.errorState.set(null);
  }

  private async finish(): Promise<void> {

    const recording = this.recording;
    const deliver = this.deliver;

    if (recording === null || deliver === null) {
      return;
    }

    this.clearLimit();
    this.stateState.set('transcribing');

    try {
      const samples = await recording.stop();

      if (!isSilent(samples)) {
        const text = await this.backend.transcribe(toBase64(encodeWav(samples)), 'auto');

        if (text.trim() !== '') {
          deliver(text);
        }
      }
    } catch (error) {
      this.errorState.set(microphoneProblem(error));
    } finally {
      this.reset();
    }
  }

  private clearLimit(): void {

    if (this.limit !== null) {
      clearTimeout(this.limit);
      this.limit = null;
    }
  }

  private reset(): void {

    this.recording = null;
    this.deliver = null;
    this.ownerState.set(null);
    this.stateState.set('idle');
  }
}

/** De melding bij een fout van de microfoon, of van de backend. */
function microphoneProblem(error: unknown): string {

  if (error instanceof DOMException) {
    return error.name === 'NotFoundError'
      ? 'No microphone was found. Connect one and try again.'
      : 'The microphone is not available. Allow it in the Windows privacy settings under Microphone, and check that no other program is using it.';
  }

  return describeError(toAppError(error));
}
