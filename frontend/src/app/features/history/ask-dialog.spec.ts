import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { HistoryAnswer } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { askHistory } from './ask-dialog';
import { allowHeavySpec } from '../../testing/heavy-spec';

const HASH = 'a1b2c3d4'.repeat(5);

const ANSWER: HistoryAnswer = {
  answer: 'The retry loop was added in March to survive flaky networks.',
  sources: [{ hash: HASH, subject: 'Retry fetch three times', author: 'Ann', date: new Date('2026-03-04T10:00:00Z'), note: 'Added the loop.' }],
};

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('AskDialog', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.askHistory.mockReturnValue(operation(ANSWER));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function open(): Promise<HTMLElement> {

    void askHistory(TestBed.inject(Dialog));

    return vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.ask');

      expect(found?.querySelector('input')).not.toBeNull();

      return found as HTMLElement;
    });
  }

  function type(root: HTMLElement, text: string): void {

    const input = root.querySelector('input') as HTMLInputElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
  }

  async function submit(root: HTMLElement): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false));
    // root is zelf het formulier.
    (root as HTMLFormElement).requestSubmit();
  }

  it('stelt de vraag en toont het antwoord met zijn bronnen', async () => {
    const root = await open();

    await vi.waitFor(() => expect(root.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true));
    type(root, 'When did the retry logic change?');
    await submit(root);

    await vi.waitFor(() => expect(root.querySelector('.ask__answer')).not.toBeNull());

    expect(backend.askHistory).toHaveBeenCalledWith(REPOSITORY.root, 'When did the retry logic change?');
    expect(root.querySelector('.ask__text')?.textContent).toContain('retry loop was added in March');
    expect(root.querySelector('.ask__hash')?.textContent).toBe('a1b2c3d');
    expect(root.querySelector('.ask__subject')?.textContent).toBe('Retry fetch three times');
    expect(root.querySelector('.ask__note')?.textContent).toBe('Added the loop.');
  });

  it('opent een bron in Historie en sluit de dialoog', async () => {
    const select = vi.spyOn(TestBed.inject(HistoryStore), 'select').mockResolvedValue(undefined);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await open();

    type(root, 'Why?');
    await submit(root);
    await vi.waitFor(() => expect(root.querySelector('.ask__source')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('.ask__source')?.click();

    await vi.waitFor(() => expect(select).toHaveBeenCalledWith(HASH));
    expect(navigate).toHaveBeenCalledWith('/history');
    await vi.waitFor(() => expect(document.querySelector('.ask')).toBeNull());
  });

  it('zegt in gewone woorden dat er geen antwoord met bron is, en toont dan geen antwoord', async () => {
    backend.askHistory.mockReturnValue(operation(ANSWER, new AppError('assistant_no_sources', '')));
    const root = await open();

    type(root, 'Why?');
    await submit(root);

    await vi.waitFor(() => expect(root.querySelector('.dialog__error')?.textContent).toContain('no commit to base an answer on'));
    expect(root.querySelector('.ask__answer')).toBeNull();
  });

  it('laat een lopende vraag annuleren, zonder fout', async () => {
    let fail: (error: AppError) => void = () => undefined;
    const result = new Promise<HistoryAnswer>((_resolve, reject) => {
      fail = reject;
    });
    const cancel = vi.fn(() => fail(new AppError('cancelled', '')));

    backend.askHistory.mockReturnValue({ result, cancel });
    const root = await open();

    type(root, 'Why?');
    await submit(root);
    await vi.waitFor(() => expect(root.textContent).toContain('Reading the history…'));

    const stop = Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent?.trim() === 'Cancel') as HTMLButtonElement;

    stop.click();

    await vi.waitFor(() => expect(cancel).toHaveBeenCalled());
    await vi.waitFor(() => expect(root.textContent).not.toContain('Reading the history…'));
    expect(root.querySelector('.dialog__error')).toBeNull();
    expect(document.querySelector('.ask')).not.toBeNull();
  });

  it('stopt de vraag (en git) ook als de dialoog met Escape dichtgaat', async () => {
    const cancel = vi.fn();

    backend.askHistory.mockReturnValue({ result: new Promise<HistoryAnswer>(() => undefined), cancel });
    const root = await open();

    type(root, 'Why?');
    await submit(root);
    await vi.waitFor(() => expect(root.textContent).toContain('Reading the history…'));

    TestBed.inject(Dialog).closeAll();

    await vi.waitFor(() => expect(cancel).toHaveBeenCalled());
  });
});
