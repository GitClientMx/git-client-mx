import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { CommandLogStore, sameFolder } from '../../core/state/command-log-store';
import { CommandEntry } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { CommandLogPage } from './command-log-page';

function entry(id: number, command: string, extra: Partial<CommandEntry> = {}): CommandEntry {

  return { id, start: new Date('2026-11-20T10:00:00Z'), dir: 'C:\\projects\\demo', command, durationMs: 12, exitCode: 0, readOnly: false, output: '', ...extra };
}

describe('CommandLogPage', () => {
  let backend: FakeBackend;

  const entries = [
    entry(3, 'git checkout nope', { exitCode: 1, output: "error: pathspec 'nope' did not match" }),
    entry(2, 'git status --porcelain', { readOnly: true }),
    entry(1, 'git fetch --all', { durationMs: 2500, dir: 'D:\\other' }),
  ];

  beforeEach(() => {
    backend = createFakeBackend();
    backend.commandLog.mockResolvedValue(entries);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(CommandLogPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.entry')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  it('shows every command with its exit code and duration', async () => {
    const root = await render();

    const rows = Array.from(root.querySelectorAll('.entry'));
    expect(rows.map((row) => row.querySelector('code')?.textContent)).toEqual(['git checkout nope', 'git status --porcelain', 'git fetch --all']);
    expect(rows[0].classList).toContain('entry--failed');
    expect(rows[0].textContent).toContain('exit 1');
    expect(rows[2].textContent).toContain('2.5 s');
  });

  it('shows the output of a failed command when the row is opened', async () => {
    const root = await render();

    expect(root.querySelector('.entry__output')).toBeNull();
    (root.querySelector('.entry__command') as HTMLButtonElement).click();
    await TestBed.inject(CommandLogStore).load();

    await vi.waitFor(() => expect(root.querySelector('.entry__output')?.textContent).toContain('did not match'));
  });

  it('shows exactly what was sent to Claude when a Claude row is opened', async () => {
    backend.commandLog.mockResolvedValue([entry(4, 'claude claude-haiku-5-5: commit message', { kind: 'claude', sent: 'Message:\nhttps://jan:<redacted>@github.com' }), ...entries]);

    const root = await render();

    (root.querySelector('.entry__command') as HTMLButtonElement).click();

    await vi.waitFor(() => expect(root.querySelector('.entry__output')?.textContent).toContain('https://jan:<redacted>@github.com'));
  });

  it('filters on errors and on reads', async () => {
    const root = await render();
    const store = TestBed.inject(CommandLogStore);

    store.onlyFailed.set(true);
    expect(store.entries().map((item) => item.id)).toEqual([3]);

    store.onlyFailed.set(false);
    store.hideReads.set(true);
    expect(store.entries().map((item) => item.id)).toEqual([3, 1]);

    store.hideReads.set(false);
    store.query.set('FETCH');
    expect(store.entries().map((item) => item.id)).toEqual([1]);
    expect(root).toBeTruthy();
  });

  it('says Failed in words for a failed command, not only with a colour', async () => {
    const root = await render();

    const rows = Array.from(root.querySelectorAll('.entry'));
    expect(rows[0].querySelector('.entry__failed')?.textContent).toContain('Failed');
    expect(rows[1].querySelector('.entry__failed')).toBeNull();
  });

  it('tells an empty log from filters that match nothing', async () => {
    const root = await render();
    const store = TestBed.inject(CommandLogStore);
    const fixture = TestBed.createComponent(CommandLogPage);

    store.query.set('no such command');
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('.empty__title')?.textContent).toContain('Nothing matches');
    expect(root).toBeTruthy();

    store.query.set('');
    await store.clear();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('.empty__title')?.textContent).toContain('No commands yet');
  });

  it('empties the log', async () => {
    await render();
    const store = TestBed.inject(CommandLogStore);

    await store.clear();

    expect(backend.clearCommandLog).toHaveBeenCalled();
    expect(store.total()).toBe(0);
  });
});

describe('sameFolder', () => {
  it('ignores slash direction, case and a trailing slash', () => {
    expect(sameFolder('C:\\Projects\\Demo\\', 'c:/projects/demo')).toBe(true);
    expect(sameFolder('C:\\projects\\demo', 'C:\\projects\\other')).toBe(false);
  });
});
