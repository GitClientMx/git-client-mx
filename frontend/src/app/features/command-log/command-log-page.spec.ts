import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { CommandLogStore, sameFolder } from '../../core/state/command-log-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { CommandEntry } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { CommandLogPage } from './command-log-page';

function entry(id: number, command: string, at: string, extra: Partial<CommandEntry> = {}): CommandEntry {

  return { id, start: new Date(`2026-11-20T10:${at}Z`), dir: REPOSITORY.root, command, durationMs: 12, exitCode: 0, readOnly: false, output: '', ...extra };
}

describe('CommandLogPage', () => {
  let backend: FakeBackend;

  const entries = [
    entry(5, 'git checkout nope', '05:00.000', { exitCode: 1, output: "error: pathspec 'nope' did not match" }),
    entry(4, 'git status --porcelain', '03:00.100', { readOnly: true }),
    entry(3, 'git log --all', '03:00.050', { readOnly: true }),
    entry(2, 'git commit -F -', '03:00.000'),
    entry(1, 'git fetch --all', '01:00.000', { durationMs: 2500, dir: 'D:\\other' }),
  ];

  beforeEach(() => {
    backend = createFakeBackend();
    backend.commandLog.mockResolvedValue(entries);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(open = true): Promise<HTMLElement> {

    if (open) {
      await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    }

    const fixture = TestBed.createComponent(CommandLogPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.command')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function texts(root: HTMLElement, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  it('groepeert in momenten, zet wat iets veranderde voluit en klapt de reads in', async () => {
    const root = await render();

    expect(texts(root, '.moment__title')).toEqual(['Checkout', 'Commit']);
    expect(texts(root, '.command__text')).toEqual(['git checkout nope', 'git commit -F -']);
    expect(texts(root, '.folded')).toEqual(['2 reads · log, status']);
    expect(root.querySelector('.head__summary')?.textContent).toContain('4 commands in this repository since');
    expect(root.querySelector('.head__summary')?.textContent).toContain('1 failed');

    root.querySelector<HTMLButtonElement>('.folded')?.click();
    await vi.waitFor(() => expect(texts(root, '.command__text')).toContain('git log --all'));
  });

  it('zegt Failed in woorden en toont rechts wat git zei', async () => {
    const root = await render();

    const failed = root.querySelector('.command--failed');

    expect(failed?.textContent).toContain('Failed');
    expect(failed?.textContent).toContain('exit 1');
    // Het eerste dat opvalt is gekozen.
    expect(root.querySelector('.detail__title')?.textContent).toBe('git checkout failed');
    expect(root.querySelector('.card--failed pre')?.textContent).toContain('did not match');
  });

  it('kiest een commando met een klik, en zegt bij welk moment het hoort', async () => {
    const root = await render();

    [...root.querySelectorAll<HTMLButtonElement>('.command__main')].find((button) => button.textContent?.includes('commit'))?.click();

    await vi.waitFor(() => expect(root.querySelector('.detail__title')?.textContent).toBe('git commit'));
    expect(root.querySelector('.facts')?.textContent).toContain('Commit at');
    expect(root.querySelector('.facts')?.textContent).toContain('with 2 reads');
    expect(root.querySelector('.detail__moment')?.textContent).toContain('2 reads');
    expect(root.querySelector('.card--failed')).toBeNull();
  });

  it('toont precies wat naar Claude ging', async () => {
    backend.commandLog.mockResolvedValue([entry(9, 'claude claude-haiku-5-5: commit message', '09:00.000', { kind: 'claude', sent: 'Message:\nhttps://jan:<redacted>@github.com' }), ...entries]);

    const root = await render();

    expect(root.querySelector('.detail__title')?.textContent).toBe('Claude: commit message');
    await vi.waitFor(() => expect(root.querySelector('.card__block--sent')?.textContent).toContain('https://jan:<redacted>@github.com'));
  });

  it('kiest Everything, Changes of Failed, en deze of alle repositories', async () => {
    const root = await render();
    const store = TestBed.inject(CommandLogStore);

    expect(store.entries().map((item) => item.id)).toEqual([5, 4, 3, 2]);

    store.show.set('changes');
    expect(store.entries().map((item) => item.id)).toEqual([5, 2]);

    store.show.set('failed');
    expect(store.entries().map((item) => item.id)).toEqual([5]);

    store.show.set('all');
    [...root.querySelectorAll<HTMLButtonElement>('[aria-label="Which repositories"] [role="radio"]')].find((radio) => radio.textContent?.trim() === 'All repositories')?.click();
    expect(store.entries().map((item) => item.id)).toEqual([5, 4, 3, 2, 1]);

    store.query.set('FETCH');
    expect(store.entries().map((item) => item.id)).toEqual([1]);
  });

  it('zet het aantal mislukte bij Failed', async () => {
    const root = await render();

    expect(texts(root, '[aria-label="Show"] [role="radio"]')).toEqual(['Everything', 'Changes', 'Failed · 1']);
  });

  it('onderscheidt een leeg log van filters die niets vinden', async () => {
    await render();
    const store = TestBed.inject(CommandLogStore);
    const fixture = TestBed.createComponent(CommandLogPage);
    const root = fixture.nativeElement as HTMLElement;

    store.query.set('no such command');
    fixture.detectChanges();
    expect(root.querySelector('.empty__title')?.textContent).toContain('Nothing matches “no such command”');

    root.querySelector<HTMLButtonElement>('.empty .link')?.click();
    expect(store.onlyThisRepository()).toBe(false);

    store.query.set('');
    await store.clear();
    fixture.detectChanges();
    expect(root.querySelector('.empty__title')?.textContent).toContain('No commands yet');
    expect(backend.clearCommandLog).toHaveBeenCalled();
  });
});

describe('sameFolder', () => {
  it('ignores slash direction, case and a trailing slash', () => {
    expect(sameFolder('C:\\Projects\\Demo\\', 'c:/projects/demo')).toBe(true);
    expect(sameFolder('C:\\projects\\demo', 'C:\\projects\\other')).toBe(false);
  });
});
