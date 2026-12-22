import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AuditEntry } from '../../core/wails/backend';
import { AuditLog, dayLabel } from './audit-log';

function entry(over: Partial<AuditEntry> = {}): AuditEntry {

  return {
    at: new Date('2026-11-28T12:00:00Z'),
    client: 'claude-code',
    tool: 'push',
    repository: 'demo',
    title: 'Push main',
    outcome: 'done',
    detail: '',
    quoteLabel: '',
    quote: '',
    count: 1,
    ...over,
  };
}

describe('AuditLog', () => {
  let fixture: ComponentFixture<AuditLog>;
  let root: HTMLElement;

  async function show(entries: AuditEntry[]): Promise<void> {

    fixture.componentRef.setInput('entries', entries);
    await fixture.whenStable();
  }

  function chips(): string[] {

    return [...root.querySelectorAll('.audit-log__tile')].map((chip) => chip.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  function rows(): string[] {

    return [...root.querySelectorAll('.audit__row')].map((row) => row.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  function options(label: string): string[] {

    return [...root.querySelectorAll(`select[aria-label="${label}"] option`)].map((option) => option.textContent?.trim() ?? '');
  }

  function chip(label: string): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('.audit-log__tile')].find((item) => item.textContent?.includes(label)) as HTMLButtonElement;
  }

  async function type(text: string): Promise<void> {

    const input = root.querySelector<HTMLInputElement>('.audit-log__search') as HTMLInputElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  async function choose(label: string, value: string): Promise<void> {

    const select = root.querySelector<HTMLSelectElement>(`select[aria-label="${label}"]`) as HTMLSelectElement;

    select.value = value;
    select.dispatchEvent(new Event('change'));
    await fixture.whenStable();
  }

  beforeEach(() => {
    fixture = TestBed.createComponent(AuditLog);
    root = fixture.nativeElement as HTMLElement;
  });

  it('houdt een opengeklapte tekst bij zijn regel als er een nieuwe regel bovenaan komt', async () => {
    const quoted = entry({ quote: 'git push --force', quoteLabel: 'Command' });

    await show([quoted]);
    const details = root.querySelector<HTMLDetailsElement>('.audit__quote') as HTMLDetailsElement;

    details.open = true;
    await show([entry({ at: new Date('2026-11-28T12:05:00Z'), tool: 'fetch', title: 'Fetch' }), { ...quoted }]);

    const open = [...root.querySelectorAll<HTMLDetailsElement>('.audit__quote')].filter((item) => item.open);

    expect(open).toHaveLength(1);
    expect(open[0].closest('.audit__row')?.textContent).toContain('git push --force');
  });

  it('toont ingeklapt wat de client schreef, en vindt het met het tekstfilter', async () => {
    await show([
      entry({ tool: 'comment_on_issue', title: 'Comment on issue #3', quoteLabel: 'Comment', quote: 'Fixed in abc.\nThanks!' }),
      entry({ title: 'Push feature' }),
    ]);

    const quote = root.querySelector('.audit__quote');

    expect(root.querySelectorAll('.audit__quote')).toHaveLength(1);
    expect(quote?.hasAttribute('open')).toBe(false);
    expect(quote?.querySelector('summary')?.textContent).toBe('Comment, as the client wrote it');
    expect(quote?.querySelector('.audit__text')?.textContent).toBe('Fixed in abc.\nThanks!');

    await type('thanks');
    expect(rows()).toHaveLength(1);
  });

  it('zegt dat er nog niets gevraagd is, en toont dan geen filters', async () => {
    await show([]);

    expect(root.textContent).toContain('No actions requested yet.');
    expect(root.querySelector('.audit-log__search')).toBeNull();
    expect(root.querySelector('.audit')).toBeNull();
  });

  it('telt de samenvatting in aanvragen en niet in regels, in een vaste volgorde, en laat uitkomsten zonder aanvragen weg', async () => {
    await show([
      entry({ outcome: 'disabled', tool: 'stage_files', title: 'Stage 2 files', count: 20 }),
      entry({ outcome: 'refused', tool: 'commit', title: 'Commit', count: 3 }),
      entry({ outcome: 'done' }),
      entry({ outcome: 'done', title: 'Push other' }),
    ]);

    // Done 2 (twee regels), Denied 3 (één regel met teller 3), Disabled 20: aanvragen, in de volgorde van de samenvatting.
    expect(chips()).toEqual(['Done 2', 'Denied 3', 'Disabled 20']);
  });

  it('telt een regel van vóór de teller (count 0) als één aanvraag, en noemt een nieuwe uitkomst bij zijn sleutel', async () => {
    await show([entry({ count: 0 }), entry({ outcome: 'cancelled', title: 'Iets nieuws', count: 2 })]);

    expect(chips()).toEqual(['Done 1', 'cancelled 2']);
    expect(rows()[1]).toContain('cancelled');
  });

  it('filtert op uitkomst met een klik op de samenvatting, en haalt het filter weg met nog een klik', async () => {
    await show([entry({ outcome: 'refused', title: 'Commit' }), entry({ outcome: 'done', title: 'Push main' }), entry({ outcome: 'done', title: 'Push other' })]);

    chip('Denied').click();
    await fixture.whenStable();

    expect(rows()).toHaveLength(1);
    expect(rows()[0]).toContain('Commit');
    expect(chip('Denied').getAttribute('aria-pressed')).toBe('true');
    expect(root.querySelector('.audit-log__count')?.textContent).toContain('Showing 1 of 3 entries');
    // De samenvatting zelf verandert niet met het filter: hij telt het hele log.
    expect(chips()).toEqual(['Done 2', 'Denied 1']);

    chip('Denied').click();
    await fixture.whenStable();

    expect(rows()).toHaveLength(3);
    expect(chip('Denied').getAttribute('aria-pressed')).toBe('false');
  });

  it('zoekt in client, tool, titel, repository en fout, zonder op hoofdletters te letten', async () => {
    await show([
      entry({ title: 'Stage 2 files', tool: 'stage_files', repository: 'alpha', client: 'claude-code', outcome: 'failed', detail: 'index.lock bestaat' }),
      entry({ title: 'Commit', tool: 'commit', repository: 'beta', client: 'andere-client' }),
    ]);

    for (const [needle, expected] of [['STAGE', 1], ['alpha', 1], ['andere', 1], ['index.lock', 1], ['commit', 1], ['niets', 0], ['  ', 2]] as const) {
      await type(needle);

      expect(rows(), `zoeken op ${needle}`).toHaveLength(expected);
    }
  });

  it('filtert op tool en client, combineert filters, en zegt dat er niets past', async () => {
    await show([
      entry({ tool: 'push', client: 'claude-code', title: 'Push main' }),
      entry({ tool: 'commit', client: 'claude-code', title: 'Commit' }),
      entry({ tool: 'push', client: 'andere-client', title: 'Push other' }),
    ]);

    // De keuzelijsten bevatten elke tool en client, op volgorde.
    expect(options('Tool')).toEqual(['All tools', 'commit', 'push']);
    expect(options('Client')).toEqual(['All clients', 'andere-client', 'claude-code']);

    await choose('Tool', 'push');

    expect(rows()).toHaveLength(2);

    await choose('Client', 'andere-client');

    expect(rows()).toHaveLength(1);
    expect(rows()[0]).toContain('Push other');

    await choose('Tool', 'commit');

    expect(root.textContent).toContain('Nothing in the log matches.');
    expect(root.querySelector('.audit')).toBeNull();
  });

  it('wist alle filters met één knop, die er alleen is als er gefilterd wordt', async () => {
    await show([entry({ title: 'Push main' }), entry({ title: 'Commit', tool: 'commit', outcome: 'refused' })]);

    expect(root.textContent).not.toContain('Clear filters');

    await type('commit');
    await choose('Tool', 'commit');
    chip('Denied').click();
    await fixture.whenStable();

    expect(rows()).toHaveLength(1);

    const clear = [...root.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Clear filters'));

    clear?.click();
    await fixture.whenStable();

    expect(rows()).toHaveLength(2);
    expect(root.textContent).not.toContain('Clear filters');
    expect((root.querySelector('.audit-log__search') as HTMLInputElement).value).toBe('');
  });

  it('toont ×N bij een herhaalde aanvraag, en niets bij één keer of een regel van vóór de teller', async () => {
    await show([entry({ title: 'Stage 2 files', outcome: 'disabled', count: 7 }), entry({ title: 'Commit', count: 1 }), entry({ title: 'Oud', count: 0 })]);

    const times = [...root.querySelectorAll('.audit__times')].map((item) => item.textContent?.trim());

    expect(times).toEqual(['×7']);
    expect(rows()[0]).toContain('Stage 2 files ×7');
  });

  it('noemt de tools die het vaakst tegen een uitgezette groep aanliepen, de drie meeste, en zwijgt als dat niet is gebeurd', async () => {
    await show([entry({ outcome: 'refused', count: 5 }), entry()]);

    expect(root.textContent).not.toContain('turned off');

    await show([
      entry({ outcome: 'disabled', tool: 'stage_files', count: 20 }),
      entry({ outcome: 'disabled', tool: 'commit', count: 7 }),
      entry({ outcome: 'disabled', tool: 'stage_files', title: 'Stage 1 file', count: 3 }),
      entry({ outcome: 'disabled', tool: 'push', count: 7 }),
      entry({ outcome: 'disabled', tool: 'fetch', count: 1 }),
    ]);

    const hint = root.querySelector('.audit-log__off-text')?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

    // 23 voor stage_files, dan commit en push met 7 (op naam), en fetch valt eraf.
    expect(hint).toContain('stage_files ×23, commit ×7, push ×7.');
    expect(hint).not.toContain('fetch');
  });

  it('volgt het log als dat verandert, met de filters erop', async () => {
    await show([entry({ title: 'Push main' })]);
    await type('main');

    expect(rows()).toHaveLength(1);

    await show([entry({ title: 'Push main' }), entry({ title: 'Merge main', tool: 'merge' }), entry({ title: 'Commit', tool: 'commit' })]);

    expect(rows()).toHaveLength(2);
    expect(root.querySelector('.audit-log__count')?.textContent).toContain('Showing 2 of 3 entries');
  });

  it('zet het log per dag, met de dag als kop', async () => {
    const now = new Date();
    const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1, 12);

    await show([entry({ at: now, title: 'Nu' }), entry({ at: now, title: 'Ook nu' }), entry({ at: yesterday, title: 'Gisteren' })]);

    expect([...root.querySelectorAll('.audit-log__day')].map((item) => item.textContent?.trim())).toEqual(['Today', 'Yesterday']);
    expect(root.querySelectorAll('.audit').length).toBe(2);
  });

  it('noemt een dag vandaag, gisteren, of bij de datum', () => {
    const now = new Date(2026, 10, 30, 9, 0);

    expect(dayLabel(new Date(2026, 10, 30, 0, 5), now)).toBe('Today');
    expect(dayLabel(new Date(2026, 10, 29, 23, 59), now)).toBe('Yesterday');
    expect(dayLabel(new Date(2026, 10, 27, 12), now)).toBe('27 Nov');
    expect(dayLabel(new Date(2025, 11, 31, 12), now)).toBe('31 Dec 2025');
  });

  it('biedt aan de groep aan te zetten die steeds werd gevraagd terwijl hij uit stond, en zegt onder de regel dat hij uit stond', async () => {
    const turnOn = vi.fn();

    fixture.componentInstance.turnOn.subscribe(turnOn);
    fixture.componentRef.setInput('groups', { push: 'sync', commit: 'commit' });
    fixture.componentRef.setInput('actions', { sync: false, commit: true });
    await show([entry({ outcome: 'disabled', tool: 'push', count: 5 }), entry({ outcome: 'disabled', tool: 'commit', count: 1 })]);

    expect(root.querySelector('.audit__why')?.textContent).toContain('Fetch, pull and push was off at that moment.');

    const button = [...root.querySelectorAll<HTMLButtonElement>('button')].find((item) => item.textContent?.trim() === 'Turn on Fetch, pull and push');

    button?.click();

    expect(turnOn).toHaveBeenCalledWith('sync');

    fixture.componentRef.setInput('actions', { sync: true, commit: true });
    await fixture.whenStable();

    expect(root.textContent).not.toContain('Turn on');
  });

  it('zet een fout onder de regel', async () => {
    await show([entry({ outcome: 'failed', detail: 'index.lock exists' })]);

    expect(root.querySelector('.audit__why')?.textContent).toBe('index.lock exists');
  });
});
