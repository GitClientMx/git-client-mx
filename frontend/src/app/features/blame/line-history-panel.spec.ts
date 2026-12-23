import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { LineHistory, LineKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { LineHistoryPanel } from './line-history-panel';

const A = 'a'.repeat(40);
const B = 'b'.repeat(40);

/** Twee commits: de nieuwste veranderde regel 4 (na een hernoeming), de oudste voegde de regels toe. */
const HISTORY: LineHistory = {
  start: 3,
  end: 4,
  more: false,
  uncommitted: false,
  commits: [
    {
      hash: B,
      authorName: 'Bob',
      authorEmail: 'bob@example.invalid',
      authorTime: new Date('2026-11-10T10:00:00Z'),
      subject: 'Sneller laden',
      intent: 'Request: Maak het laden sneller',
      diff: {
        oldPath: 'oud.go',
        newPath: 'nieuw.go',
        binary: false,
        tooLarge: false,
        oldMode: '',
        newMode: '',
        submodule: null,
        lfs: null,
        hunks: [
          {
            header: '@@ -3,2 +3,2 @@',
            oldStart: 3,
            oldLines: 2,
            newStart: 3,
            newLines: 2,
            lines: [
              { kind: LineKind.LineContext, content: 'func Een() {', oldNumber: 3, newNumber: 3, noNewline: false },
              { kind: LineKind.LineDeleted, content: '\treturn 1', oldNumber: 4, newNumber: 0, noNewline: false },
              { kind: LineKind.LineAdded, content: '\treturn 2', oldNumber: 0, newNumber: 4, noNewline: false },
            ],
          },
        ],
      },
    },
    {
      hash: A,
      authorName: 'Ann',
      authorEmail: 'ann@example.invalid',
      authorTime: new Date('2026-11-01T10:00:00Z'),
      subject: 'Eerste',
      intent: '',
      diff: { oldPath: '', newPath: 'oud.go', binary: false, tooLarge: false, oldMode: '', newMode: '', hunks: [], submodule: null, lfs: null },
    },
  ],
};

describe('LineHistoryPanel', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.lineHistory.mockReturnValue(operation(HISTORY));
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: 'history', children: [] }]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  function render(inputs: { lines?: { start: number; end: number } | null; fn?: string | null; rev?: string }): ComponentFixture<LineHistoryPanel> {

    const fixture = TestBed.createComponent(LineHistoryPanel);

    fixture.componentRef.setInput('path', 'nieuw.go');
    fixture.componentRef.setInput('rev', inputs.rev ?? '');
    fixture.componentRef.setInput('lines', inputs.lines ?? null);
    fixture.componentRef.setInput('fn', inputs.fn ?? null);
    fixture.autoDetectChanges();

    return fixture;
  }

  function text(fixture: ComponentFixture<LineHistoryPanel>): string {

    return (fixture.nativeElement as HTMLElement).textContent ?? '';
  }

  it('toont elke commit die de regels veranderde, met alleen dat stuk diff', async () => {
    const fixture = render({ lines: { start: 3, end: 4 }, rev: B });
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.commit').length).toBe(2));
    expect(backend.lineHistory).toHaveBeenCalledWith(REPOSITORY.root, { path: 'nieuw.go', rev: B, start: 3, end: 4, function: '' });
    expect(root.querySelector('.head__title')?.textContent).toBe('History of lines 3–4');

    const first = root.querySelectorAll('.commit')[0];

    expect(first.querySelector('.commit__subject')?.textContent?.trim()).toBe('Sneller laden');
    expect(first.querySelector('.commit__intent')).not.toBeNull();
    expect(first.querySelector('.commit__renamed')?.textContent).toBe('Renamed: oud.go → nieuw.go');
    expect([...first.querySelectorAll('.excerpt__line')].map((line) => line.className.includes('is-added'))).toEqual([false, false, true]);
    expect(first.querySelector('.excerpt__line.is-deleted .excerpt__content')?.textContent).toBe('\treturn 1');
    // Dezelfde regels als gevraagd: geen opmerking over HEAD.
    expect(root.querySelector('.note')).toBeNull();
  });

  it('opent een commit in Historie met een klik', async () => {
    const select = vi.spyOn(TestBed.inject(HistoryStore), 'select').mockResolvedValue(undefined);
    const fixture = render({ lines: { start: 3, end: 4 } });
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.commit__head').length).toBe(2));
    root.querySelector<HTMLButtonElement>('.commit__head')?.click();

    await vi.waitFor(() => expect(select).toHaveBeenCalledWith(B));
    expect(TestBed.inject(Router).url).toBe('/history');
  });

  it('zegt waar regels uit de werkmap in HEAD staan, en dat ze nog niet gecommit zijn', async () => {
    let fixture = render({ lines: { start: 5, end: 6 } });

    await vi.waitFor(() => expect(text(fixture)).toContain('In HEAD these are lines 3–4.'));

    backend.lineHistory.mockReturnValue(operation({ start: 0, end: 0, commits: [], more: false, uncommitted: true }));
    fixture = render({ lines: { start: 1, end: 1 } });
    await vi.waitFor(() => expect(text(fixture)).toContain("These lines aren't committed yet"));
  });

  it('is af te breken terwijl git zoekt, en dan opnieuw te proberen', async () => {
    const cancel = vi.fn();

    backend.lineHistory.mockReturnValueOnce({ result: new Promise<LineHistory>(() => undefined), cancel });
    const fixture = render({ lines: { start: 3, end: 4 } });
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(text(fixture)).toContain('Following the lines through the history'));
    root.querySelector<HTMLButtonElement>('.message .button')?.click();

    await vi.waitFor(() => expect(text(fixture)).toContain('Stopped.'));
    expect(cancel).toHaveBeenCalled();

    root.querySelector<HTMLButtonElement>('.message .button')?.click();
    await vi.waitFor(() => expect(root.querySelectorAll('.commit').length).toBe(2));
    expect(backend.lineHistory).toHaveBeenCalledTimes(2);
  });

  it('breekt het zoeken af als het paneel verdwijnt', async () => {
    const cancel = vi.fn();

    backend.lineHistory.mockReturnValueOnce({ result: new Promise<LineHistory>(() => undefined), cancel });
    const fixture = render({ lines: { start: 3, end: 4 } });

    await vi.waitFor(() => expect(backend.lineHistory).toHaveBeenCalled());
    fixture.destroy();
    expect(cancel).toHaveBeenCalled();
  });

  it('vraagt zonder functie alleen om de naam, en geeft die door', async () => {
    const fixture = render({ fn: '' });
    const root = fixture.nativeElement as HTMLElement;
    const names: string[] = [];

    fixture.componentInstance.functionChange.subscribe((name) => names.push(name));
    await fixture.whenStable();

    expect(backend.lineHistory).not.toHaveBeenCalled();
    expect(root.querySelector('.head__title')?.textContent).toBe('History of a function');

    const input = root.querySelector<HTMLInputElement>('.function__input');

    if (input === null) {
      throw new Error('no input');
    }

    input.value = '  Blame ';
    root.querySelector('form')?.dispatchEvent(new Event('submit', { cancelable: true }));
    expect(names).toEqual(['Blame']);
  });

  it('toont de geschiedenis van een functie, en wat git zegt als hij haar niet vindt', async () => {
    backend.lineHistory.mockReturnValue(operation(HISTORY, new AppError('git_failed', "fatal: -L parameter 'Drie' starting at line 1: no match")));
    const fixture = render({ fn: 'func Drie() {' });
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.message--error')?.textContent).toContain("Git couldn't follow these lines."));
    expect(root.querySelector('.message__detail')?.textContent).toContain('no match');
    expect(root.querySelector('.head__title')?.textContent).toBe('History of Drie');
    expect(root.querySelector<HTMLInputElement>('.function__input')?.value).toBe('func Drie() {');
    expect(backend.lineHistory).toHaveBeenCalledWith(REPOSITORY.root, { path: 'nieuw.go', rev: '', start: 0, end: 0, function: 'func Drie() {' });
  });

  it('toont tijdens het zoeken hoe lang het al duurt, en zegt dat git geen voortgang geeft', async () => {
    backend.lineHistory.mockReturnValueOnce({ result: new Promise<LineHistory>(() => undefined), cancel: vi.fn() });
    const fixture = render({ lines: { start: 3, end: 4 } });
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.message__elapsed')?.textContent?.trim()).toBe('0 s'));
    expect(text(fixture)).toContain("Git can't tell how far it is");
    // Onder load kan de teller een seconde overslaan: de eis is dat hij loopt, niet dat hij precies op 1 s uitkomt.
    await vi.waitFor(() => expect(root.querySelector('.message__elapsed')?.textContent?.trim()).toMatch(/^[1-9]\d* s$/), { timeout: 3000 });
  });

  it('toont tijdens het zoeken hoeveel commits git al vond, en zegt dan niet meer dat er geen voortgang is', async () => {
    backend.lineHistory.mockReturnValueOnce({ result: new Promise<LineHistory>(() => undefined), cancel: vi.fn() });
    backend.lineHistoryProgress.mockResolvedValue({ found: 12 });
    const fixture = render({ lines: { start: 3, end: 4 } });
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.message__found')?.textContent).toContain('Found 12 commits so far'), { timeout: 3000 });
    expect(backend.lineHistoryProgress).toHaveBeenCalledWith(REPOSITORY.root);
    expect(text(fixture)).not.toContain("Git can't tell how far it is");
    // Cancel blijft er, ook met een teller.
    expect(root.querySelector('.button-row button')?.textContent?.trim()).toBe('Cancel');
  });
});
