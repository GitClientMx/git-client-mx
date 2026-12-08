import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, voiceStatus } from '../../testing/fake-backend';
import { Recording } from '../voice/microphone';
import { AppError } from '../wails/app-error';
import { DictationStore } from './dictation-store';
import { ToastStore } from './toast-store';

/** De melding van de laatste fout rechtsonder, of `undefined`. */
function lastToast(): string | undefined {

  const toast = TestBed.inject(ToastStore).toasts().at(-1);

  return toast?.kind === 'error' ? `${toast.title ?? ''}: ${toast.message}` : undefined;
}

/** Een opname met de gegeven samples. */
function fakeRecording(samples: Float32Array, cancel = vi.fn()): Recording {

  return { stop: vi.fn().mockResolvedValue(samples), cancel } as unknown as Recording;
}

describe('DictationStore', () => {
  let backend: FakeBackend;
  let store: DictationStore;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(DictationStore);
  });

  afterEach(() => vi.restoreAllMocks());

  it('laat de knop zien als de backend dicteren kan', async () => {
    expect(store.supported()).toBe(false);

    await store.load();
    expect(store.supported()).toBe(true);

    backend.voiceStatus.mockResolvedValue(voiceStatus({ supported: false }));
    await store.load();
    expect(store.supported()).toBe(false);
  });

  it('haalt de spraakherkenning weg en leest de status opnieuw', async () => {
    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: false, fastInstalled: false, accurateInstalled: false }));

    await store.remove();

    expect(backend.removeVoice).toHaveBeenCalledOnce();
    expect(store.ready()).toBe(false);
    expect(store.state()).toBe('idle');
  });

  it('meldt dat verwijderen niet lukte en komt weer in rust', async () => {
    backend.removeVoice.mockRejectedValue(new AppError('voice_busy', ''));

    await store.remove();

    expect(lastToast()).toContain('not removed');
    expect(store.state()).toBe('idle');
  });

  it('rekent de voortgang van het installeren uit', async () => {
    backend.voiceStatus.mockResolvedValue(voiceStatus({ installing: true, done: 50, total: 200 }));
    await store.load();

    expect(store.percent()).toBe(25);
  });

  it('meldt een mislukte installatie en komt weer in rust', async () => {
    backend.installVoice.mockRejectedValue(new AppError('voice_checksum', ''));

    await store.install();

    expect(lastToast()).toContain('checksum');
    expect(store.state()).toBe('idle');
  });

  it('neemt op, transcribeert en geeft de tekst aan wie begon', async () => {
    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.2, -0.3, 0.1])));
    backend.transcribe.mockResolvedValue('hello world');
    const owner = {};
    const deliver = vi.fn();

    await store.toggle(owner, deliver);
    expect(store.state()).toBe('recording');
    expect(store.owner()).toBe(owner);

    await store.toggle(owner, deliver);

    expect(backend.transcribe).toHaveBeenCalledWith(expect.any(String), 'nl', 'fast');
    expect(deliver).toHaveBeenCalledWith('hello world');
    expect(store.state()).toBe('idle');
    expect(store.owner()).toBeNull();
  });

  it('dicteert standaard in het Nederlands en laat de taal wisselen', () => {
    expect(store.language()).toBe('nl');

    store.nextLanguage();
    expect(store.language()).toBe('en');

    store.nextLanguage();
    expect(store.language()).toBe('auto');

    store.nextLanguage();
    expect(store.language()).toBe('nl');
  });

  it('stuurt de gekozen taal mee naar whisper', async () => {
    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.2, -0.3])));
    backend.transcribe.mockResolvedValue('hello');
    const owner = {};

    store.setLanguage('en');
    await store.toggle(owner, vi.fn());
    await store.toggle(owner, vi.fn());

    expect(backend.transcribe).toHaveBeenCalledWith(expect.any(String), 'en', 'fast');
  });

  it('onthoudt de taal tot de volgende start van de app', () => {
    store.setLanguage('auto');

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });

    expect(TestBed.inject(DictationStore).language()).toBe('auto');
  });

  it('valt terug op Nederlands bij een onbekende bewaarde taal', () => {
    localStorage.setItem('dictation-language', 'klingon');

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });

    expect(TestBed.inject(DictationStore).language()).toBe('nl');
  });

  it('dicteert standaard met het snelle model en laat de kwaliteit wisselen', () => {
    expect(store.quality()).toBe('fast');

    store.nextQuality();
    expect(store.quality()).toBe('accurate');

    store.nextQuality();
    expect(store.quality()).toBe('fast');
  });

  it('stuurt de gekozen kwaliteit mee naar whisper', async () => {
    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.2, -0.3])));
    backend.transcribe.mockResolvedValue('hello');
    const owner = {};

    store.setQuality('accurate');
    await store.toggle(owner, vi.fn());
    await store.toggle(owner, vi.fn());

    expect(backend.transcribe).toHaveBeenCalledWith(expect.any(String), 'nl', 'accurate');
  });

  it('onthoudt de kwaliteit tot de volgende start van de app', () => {
    store.setQuality('accurate');

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });

    expect(TestBed.inject(DictationStore).quality()).toBe('accurate');
  });

  it('valt terug op snel bij een onbekende bewaarde kwaliteit', () => {
    localStorage.setItem('dictation-quality', 'turbo');

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });

    expect(TestBed.inject(DictationStore).quality()).toBe('fast');
  });

  it('is klaar als het model van de gekozen kwaliteit er staat', async () => {
    expect(store.ready()).toBe(false);

    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: true, fastInstalled: true, accurateInstalled: false }));
    await store.load();
    expect(store.ready()).toBe(true);

    store.setQuality('accurate');
    expect(store.ready()).toBe(false);

    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: true, fastInstalled: false, accurateInstalled: true }));
    await store.load();
    expect(store.ready()).toBe(true);

    store.setQuality('fast');
    expect(store.ready()).toBe(false);
  });

  it('haalt het model van de gekozen kwaliteit op', async () => {
    store.setQuality('accurate');

    await store.install();

    expect(backend.installVoice).toHaveBeenCalledWith('accurate');
  });

  it('opent de microfoon niet alvast als het gekozen model er niet staat', async () => {
    const warmUp = vi.spyOn(Recording, 'warmUp').mockImplementation(() => undefined);

    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: true, fastInstalled: true, accurateInstalled: false }));
    await store.load();
    store.setQuality('accurate');
    store.warmUp();

    expect(warmUp).not.toHaveBeenCalled();
  });

  it('stuurt stilte niet naar whisper', async () => {
    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array(1000)));
    const owner = {};
    const deliver = vi.fn();

    await store.toggle(owner, deliver);
    await store.toggle(owner, deliver);

    expect(backend.transcribe).not.toHaveBeenCalled();
    expect(deliver).not.toHaveBeenCalled();
    expect(store.state()).toBe('idle');
  });

  it('laat een andere knop er niet tussen komen', async () => {
    const start = vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.5])));

    await store.toggle({}, vi.fn());
    await store.toggle({}, vi.fn());

    expect(start).toHaveBeenCalledTimes(1);
    expect(store.state()).toBe('recording');
  });

  it('meldt een microfoon die niet mag of er niet is', async () => {
    vi.spyOn(Recording, 'start').mockRejectedValue(new DOMException('no', 'NotFoundError'));
    await store.toggle({}, vi.fn());
    expect(lastToast()).toContain('No microphone');
    expect(store.state()).toBe('idle');

    vi.spyOn(Recording, 'start').mockRejectedValue(new DOMException('no', 'NotAllowedError'));
    await store.toggle({}, vi.fn());
    expect(lastToast()).toContain('privacy settings');
  });

  it('meldt een fout van de backend bij het transcriberen', async () => {
    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.5])));
    backend.transcribe.mockRejectedValue(new AppError('voice_failed', 'crash'));
    const owner = {};

    await store.toggle(owner, vi.fn());
    await store.toggle(owner, vi.fn());

    expect(lastToast()).toContain('Dictation failed');
    expect(lastToast()).toContain('speech recognition failed');
    expect(store.state()).toBe('idle');
  });

  it('opent de microfoon alvast, maar alleen als er gedicteerd kan worden', async () => {
    const warmUp = vi.spyOn(Recording, 'warmUp').mockImplementation(() => undefined);

    // Nog niet geladen: geen status, dus geen microfoon openen.
    store.warmUp();
    expect(warmUp).not.toHaveBeenCalled();

    // Niet geïnstalleerd: er is niets om mee te dicteren.
    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: false }));
    await store.load();
    store.warmUp();
    expect(warmUp).not.toHaveBeenCalled();

    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: true }));
    await store.load();
    store.warmUp();
    expect(warmUp).toHaveBeenCalledTimes(1);
  });

  it('opent de microfoon niet alvast tijdens een opname', async () => {
    const warmUp = vi.spyOn(Recording, 'warmUp').mockImplementation(() => undefined);

    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: true }));
    await store.load();
    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.5])));
    await store.toggle({}, vi.fn());

    store.warmUp();

    expect(warmUp).not.toHaveBeenCalled();
  });

  it('start geen tweede opname terwijl de eerste nog begint', async () => {
    let finishStart: (recording: Recording) => void = () => undefined;
    const start = vi.spyOn(Recording, 'start').mockReturnValue(new Promise<Recording>((resolve) => {
      finishStart = resolve;
    }));

    const first = store.toggle({}, vi.fn());
    await store.toggle({}, vi.fn());

    expect(start).toHaveBeenCalledTimes(1);

    finishStart(fakeRecording(new Float32Array([0.5])));
    await first;

    expect(store.state()).toBe('recording');
  });

  it('gooit een opname weg bij cancel', async () => {
    const cancel = vi.fn();
    const deliver = vi.fn();

    vi.spyOn(Recording, 'start').mockResolvedValue(fakeRecording(new Float32Array([0.5]), cancel));
    await store.toggle({}, deliver);

    store.cancel();

    expect(cancel).toHaveBeenCalled();
    expect(store.state()).toBe('idle');
    expect(deliver).not.toHaveBeenCalled();
  });
});
