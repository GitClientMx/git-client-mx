import { Injectable, computed, inject, signal } from '@angular/core';

import { Recording } from '../voice/microphone';
import { encodeWav, isSilent, toBase64 } from '../voice/wav';
import { Backend, VoiceStatus } from '../wails/backend';
import { describeCaught } from '../wails/error-messages';
import { ToastStore } from './toast-store';
import { readStored, writeStored } from '../../shared/storage';

/** Een opname langer dan dit stopt vanzelf: de backend neemt hooguit bijna vijf minuten aan. */
export const MAX_RECORDING_MS = 240_000;

/** Hoe vaak de voortgang van het installeren wordt opgehaald. */
const POLL_MS = 500;

/** Wat dicteren op dit moment doet. */
export type DictationState = 'idle' | 'recording' | 'transcribing' | 'installing' | 'removing';

/**
 * De taal waarin je dicteert. `auto` laat whisper raden, en dat gaat bij korte opnames vaak mis (Nederlands wordt
 * Duits of Afrikaans); daarom is `nl` de standaard.
 */
export type DictationLanguage = 'nl' | 'en' | 'auto';

/** De talen in de volgorde waarin de knop ze afloopt. */
export const DICTATION_LANGUAGES: readonly DictationLanguage[] = ['nl', 'en', 'auto'];

const LANGUAGE_KEY = 'dictation-language';

/**
 * Welk model er herkent wordt: `fast` is klein en snel, `accurate` is groot (574 MB) en veel beter in Nederlands, maar
 * ongeveer vier keer trager. Bij een nieuwe installatie is `fast` de standaard: dat is wat er al staat, zonder grote download.
 */
export type DictationQuality = 'fast' | 'accurate';

/** De kwaliteiten in de volgorde waarin de knop ze afloopt. */
export const DICTATION_QUALITIES: readonly DictationQuality[] = ['fast', 'accurate'];

const QUALITY_KEY = 'dictation-quality';

/**
 * Dicteren: een opname met de microfoon, op de machine zelf omgezet in tekst door whisper. Er is
 * er één tegelijk; wie de opname startte (`owner`) krijgt de tekst. Wat misgaat (geen microfoon,
 * een download die niet lukt) is een melding rechtsonder (ToastStore), niet naast de knop: er
 * staan microfoonknoppen op meer plekken, en de melding hoort bij de klik, niet bij een plek.
 */
@Injectable({ providedIn: 'root' })
export class DictationStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  private readonly statusState = signal<VoiceStatus | null>(null);
  private readonly stateState = signal<DictationState>('idle');
  private readonly ownerState = signal<object | null>(null);
  private readonly languageState = signal<DictationLanguage>(readLanguage());
  private readonly qualityState = signal<DictationQuality>(readQuality());

  private recording: Recording | null = null;
  /** Of er een opname wordt gestart: dat kan even duren (de microfoon wacht tot er geluid is) en mag niet dubbel. */
  private starting = false;
  private limit: ReturnType<typeof setTimeout> | null = null;
  private deliver: ((text: string) => void) | null = null;

  /** Of dit kan (Windows, met venster) en of het geïnstalleerd is; `null` tot het geladen is. */
  readonly status = this.statusState.asReadonly();
  readonly state = this.stateState.asReadonly();
  /** Wie nu opneemt of transcribeert. */
  readonly owner = this.ownerState.asReadonly();
  /** De taal van de volgende opname; blijft bewaard op deze machine. */
  readonly language = this.languageState.asReadonly();
  /** Het model van de volgende opname; blijft bewaard op deze machine. */
  readonly quality = this.qualityState.asReadonly();
  /** Of de knop getoond hoort te worden. */
  readonly supported = computed(() => this.statusState()?.supported === true);
  /** Of het model van de gekozen kwaliteit klaarstaat, en er dus gedicteerd kan worden. */
  readonly ready = computed(() => {
    const status = this.statusState();

    return this.qualityState() === 'accurate' ? status?.accurateInstalled === true : status?.fastInstalled === true;
  });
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

  /** Haalt de spraakherkenning op, met het model van de gekozen kwaliteit; de voortgang staat in `percent`. */
  async install(): Promise<void> {

    if (this.stateState() !== 'idle') {
      return;
    }

    this.stateState.set('installing');

    const timer = setInterval(() => void this.load(), POLL_MS);

    try {
      await this.backend.installVoice(this.qualityState());
    } catch (error) {
      this.toasts.failure(error, 'Speech recognition was not downloaded');
    } finally {
      clearInterval(timer);
      this.stateState.set('idle');
      await this.load();
    }
  }

  /** Haalt de spraakherkenning weg: het programma en beide modellen. Niet terwijl er iets loopt. */
  async remove(): Promise<void> {

    if (this.stateState() !== 'idle' || this.starting) {
      return;
    }

    this.stateState.set('removing');

    try {
      await this.backend.removeVoice();
    } catch (error) {
      this.toasts.failure(error, 'Speech recognition was not removed');
    } finally {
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

    if (state !== 'idle' || this.starting) {
      return;
    }

    this.starting = true;

    try {
      this.recording = await Recording.start();
    } catch (error) {
      this.toasts.error(microphoneProblem(error), { title: 'Dictation failed' });

      return;
    } finally {
      this.starting = false;
    }

    this.deliver = deliver;
    this.ownerState.set(owner);
    this.stateState.set('recording');
    this.limit = setTimeout(() => void this.finish(), MAX_RECORDING_MS);
  }

  /**
   * Opent de microfoon alvast, bijvoorbeeld als de muis op de knop komt. Een net geopende microfoon geeft eerst een moment
   * stilte, en wie meteen na de klik praat, mist anders zijn eerste woord. Doet niets zolang er niet gedicteerd kan worden.
   */
  warmUp(): void {

    if (this.stateState() === 'idle' && !this.starting && this.ready()) {
      Recording.warmUp();
    }
  }

  /** Gooit een lopende opname weg, zonder tekst. */
  cancel(): void {

    this.clearLimit();
    this.recording?.cancel();
    this.reset();
  }

  /** Kiest de taal van de volgende opnames en onthoudt hem. */
  setLanguage(language: DictationLanguage): void {

    this.languageState.set(language);
    writeStored(LANGUAGE_KEY, language);
  }

  /** Gaat naar de volgende taal van `DICTATION_LANGUAGES`; wat al loopt, houdt zijn taal. */
  nextLanguage(): void {

    const index = DICTATION_LANGUAGES.indexOf(this.languageState());

    this.setLanguage(DICTATION_LANGUAGES[(index + 1) % DICTATION_LANGUAGES.length]);
  }

  /** Kiest het model van de volgende opnames en onthoudt het. */
  setQuality(quality: DictationQuality): void {

    this.qualityState.set(quality);
    writeStored(QUALITY_KEY, quality);
  }

  /** Gaat naar de volgende kwaliteit van `DICTATION_QUALITIES`; wat al loopt, houdt zijn model. */
  nextQuality(): void {

    const index = DICTATION_QUALITIES.indexOf(this.qualityState());

    this.setQuality(DICTATION_QUALITIES[(index + 1) % DICTATION_QUALITIES.length]);
  }

  private async finish(): Promise<void> {

    const recording = this.recording;
    const deliver = this.deliver;

    if (recording === null || deliver === null) {
      return;
    }

    // De taal van het moment van stoppen: wie hem tijdens het opnemen wisselt, bedoelt de opname die loopt.
    const language = this.languageState();
    const quality = this.qualityState();

    this.clearLimit();
    this.stateState.set('transcribing');

    try {
      const samples = await recording.stop();

      if (!isSilent(samples)) {
        const text = await this.backend.transcribe(toBase64(encodeWav(samples)), language, quality);

        if (text.trim() !== '') {
          deliver(text);
        }
      }
    } catch (error) {
      this.toasts.error(microphoneProblem(error), { title: 'Dictation failed' });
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

function readLanguage(): DictationLanguage {

  const stored = readStored(LANGUAGE_KEY);

  return DICTATION_LANGUAGES.find((language) => language === stored) ?? 'nl';
}

function readQuality(): DictationQuality {

  const stored = readStored(QUALITY_KEY);

  return DICTATION_QUALITIES.find((quality) => quality === stored) ?? 'fast';
}

/** De melding bij een fout van de microfoon, of van de backend. */
function microphoneProblem(error: unknown): string {

  if (error instanceof DOMException) {
    return error.name === 'NotFoundError'
      ? 'No microphone was found. Connect one and try again.'
      : 'The microphone is not available. Allow it in the Windows privacy settings under Microphone, and check that no other program is using it.';
  }

  return describeCaught(error);
}
