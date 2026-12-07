import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AssistantStore } from '../../core/state/assistant-store';
import { AppError } from '../../core/wails/app-error';
import { QueueSmell, QueueState, RiskLevel, ScopeReason, SmellKind } from '../../core/wails/backend';
import { assistantStatus, createFakeBackend, FakeBackend, mergeDossier, provideFakeBackend, queueItem, REPOSITORY } from '../../testing/fake-backend';
import { hotspot } from '../../testing/fake-hotspots';
import { MergeDossierChoice, MergeDossierContext, confirmMergeDossier, dossierSummary } from './merge-dossier-dialog';

describe('MergeDossierDialog', () => {
  let backend: FakeBackend;
  const path = `${REPOSITORY.root}\\.claude\\worktrees\\one`;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /**
   * Opent het paneel en wacht tot het dossier er is; zonder `key` heeft de assistent geen
   * API-sleutel. De keuze zit in een object: een Promise als resultaat van een async functie zou
   * anders pas klaar zijn als de dialoog sluit.
   */
  async function open(context: Partial<MergeDossierContext> = {}, key = false): Promise<{ choice: Promise<MergeDossierChoice | null> }> {

    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: key }));
    await TestBed.inject(AssistantStore).loadStatus();

    const choice = confirmMergeDossier(TestBed.inject(Dialog), {
      root: REPOSITORY.root,
      path,
      branch: 'agent/one',
      base: 'main',
      lines: ['The 2 commits of one are added to main, with a merge commit.'],
      queued: false,
      ...context,
    });

    await vi.waitFor(() => expect(panel()?.textContent).not.toContain('Loading the dossier…'));
    await settle();

    return { choice };
  }

  /** Wacht tot Angular de dialoog bijwerkte: zonder zone gebeurt dat na een event pas later. */
  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function panel(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.dossier');
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...(panel()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent?.trim() === label);
  }

  function field(): HTMLTextAreaElement | null {

    return panel()?.querySelector('textarea') ?? null;
  }

  async function type(text: string): Promise<void> {

    const input = field() as HTMLTextAreaElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    await settle();
  }

  function texts(selector: string): string[] {

    return [...(panel()?.querySelectorAll(selector) ?? [])].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  it('toont waarom de agent het deed, wat hij meldde en de commits, met het sjabloon als bericht', async () => {
    const { choice } = await open();

    expect(backend.mergeDossier).toHaveBeenCalledWith(REPOSITORY.root, path);
    expect(panel()?.querySelector('.dialog__title')?.textContent).toBe('Merge agent/one into main?');
    expect(panel()?.textContent).toContain('The 2 commits of one are added to main');
    expect(texts('.dossier__summary')).toEqual(['2 commits · 2 files · +40 −3']);
    expect(texts('.dossier__question')).toEqual(['Add rate limiting to the login']);
    expect(texts('.dossier__approach')).toEqual(['A token bucket per IP']);
    expect(panel()?.textContent).toContain('Rate limiting works, tests pass');
    expect(texts('.dossier__commit .mono')).toEqual(['1111111', '2222222']);
    expect(texts('.dossier__commit .selectable')).toEqual(['Add a token bucket', 'Test the bucket']);
    // Zonder API-sleutel: het sjabloon, en geen Claude.
    expect(field()?.value).toBe("Merge branch 'agent/one': Add rate limiting to the login\n\nWhy:\n- Add rate limiting to the login");
    expect(texts('.dossier__source')).toEqual(['Made from the dossier.']);
    expect(button('Suggest with Claude')).toBeUndefined();
    expect(backend.suggestMergeMessage).not.toHaveBeenCalled();

    // De gebruiker past het bericht aan en merget.
    await type('  Merge branch \'agent/one\': my words\n');
    expect(texts('.dossier__source')).toEqual(['Edited by you.']);
    button('Merge into main')?.click();

    await expect(choice).resolves.toEqual({ action: 'merge', message: "Merge branch 'agent/one': my words" });
  });

  it('laat Claude het bericht schrijven als er een API-sleutel is, maar houdt wat de gebruiker al typte', async () => {
    let answer!: (message: string) => void;

    backend.suggestMergeMessage.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));

    const { choice } = await open({}, true);

    await vi.waitFor(() => expect(texts('.dossier__source')).toEqual(['Claude is writing a message…']));
    await type('Mine');
    answer('From Claude');
    await vi.waitFor(() => expect(button('Suggest with Claude')?.disabled).toBe(false));
    expect(field()?.value).toBe('Mine');

    // Er zelf om vragen vervangt het wel.
    button('Suggest with Claude')?.click();
    await vi.waitFor(() => expect(field()?.value).toBe("Merge branch 'agent/one': rate limiting for the login\n\nSuggested by Claude."));
    expect(texts('.dossier__source')).toEqual(['Written by Claude from the dossier.']);
    expect(backend.suggestMergeMessage).toHaveBeenCalledTimes(2);

    button('Cancel')?.click();
    await expect(choice).resolves.toBeNull();
  });

  it('zegt het als Claude geen bericht kon schrijven, en houdt het sjabloon', async () => {
    backend.suggestMergeMessage.mockRejectedValueOnce(new AppError('assistant_problem', 'overloaded: try later'));

    await open({}, true);

    await vi.waitFor(() => expect(panel()?.querySelector('.dossier__problem')?.textContent).toContain('Claude could not write a message'));
    expect(field()?.value).toContain('Why:');
  });

  it('toont in de wachtrij de tests en de review, en merget met het bericht van de proef-merge', async () => {
    const item = queueItem('one', {
      state: QueueState.QueueReady,
      message: 'Merge branch \'agent/one\': tested',
      test: { command: 'npm test', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 72_000, wsl: false, distro: '', quick: false },
      review: { summary: 'Adds a retry.', findings: [{ severity: 'warning', file: 'sync.go', line: 12, message: 'Leftover debug print.' }], smells: [] },
    });

    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: item, message: item.message }));

    const { choice } = await open({ queued: true }, true);

    expect(panel()?.textContent).toContain('Tests passed in 1 min 12 s');
    expect(panel()?.textContent).toContain('Claude: Adds a retry. (1 warning)');
    expect(texts('.dossier__finding')).toEqual(['sync.go:12 Leftover debug print.']);
    expect(field()?.value).toBe("Merge branch 'agent/one': tested");
    expect(texts('.dossier__source')).toEqual(['The message of the tested trial merge.']);
    // In de wachtrij schreef Claude al bij de proef-merge.
    expect(button('Suggest with Claude')).toBeUndefined();
    expect(backend.suggestMergeMessage).not.toHaveBeenCalled();

    button('Merge into main')?.click();
    await expect(choice).resolves.toEqual({ action: 'merge', message: "Merge branch 'agent/one': tested" });
  });

  it('noemt de agent-smells van de proef-merge, de eerste tien met waar ze staan', async () => {
    const skipped: QueueSmell = { kind: SmellKind.SmellSkippedTest, file: 'src/app.spec.ts', line: 0, pattern: 'it.skip', text: "it.skip('x')" };
    const removed: QueueSmell = { kind: SmellKind.SmellRemovedTest, file: 'a_test.go', line: 0, pattern: '', text: '' };
    const smells = [...Array.from({ length: 11 }, (_, i) => ({ ...skipped, line: i + 1 })), removed];

    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: queueItem('one', { smells }), message: "Merge branch 'agent/one'" }));

    await open({ queued: true });

    expect(texts('.dossier__line--warning')).toEqual(['Lowered the bar? 11 skipped tests, 1 removed test file']);
    expect(texts('.dossier__smell:not(.dossier__muted)')).toHaveLength(10);
    expect(texts('.dossier__smell')[0]).toBe('Skipped testsrc/app.spec.ts:1it.skip');
    expect(texts('.dossier__smell.dossier__muted')).toEqual(['… and 2 more on the card']);
  });

  it('zet het oordeel van Claude onder elke smell waar hij er een over had', async () => {
    const skipped: QueueSmell = { kind: SmellKind.SmellSkippedTest, file: 'src/app.spec.ts', line: 3, pattern: 'it.skip', text: "it.skip('x')" };
    const removed: QueueSmell = { kind: SmellKind.SmellRemovedTest, file: 'a_test.go', line: 0, pattern: '', text: '' };
    const review = {
      summary: 'Skips a test.',
      findings: [],
      smells: [{ smell: 1, warranted: true, reason: 'The skip hides a failing assertion.' }],
    };

    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: queueItem('one', { smells: [skipped, removed], review }), message: "Merge branch 'agent/one'" }));

    await open({ queued: true });

    // Alleen het eerste teken kreeg een oordeel; het tweede blijft zonder.
    expect(texts('.dossier__smell-verdict')).toEqual(['Claude: a real concern. The skip hides a failing assertion.']);
    expect(document.querySelector('.dossier__smell-verdict--warranted')).not.toBeNull();
  });

  it('waarschuwt voor bestanden buiten de genoemde bestanden, zonder Claude', async () => {
    const outside = [
      { path: 'package-lock.json', reason: ScopeReason.ScopeLockfile },
      { path: 'docs/a.md', reason: ScopeReason.ScopeOtherDir },
    ];

    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { scope: { named: ['src/a.go'], outside } }));

    await open();

    expect(texts('.dossier__line--warning')).toEqual(['2 files outside the files the request names']);
    expect(texts('.dossier__scope')).toEqual(['package-lock.jsonlockfile', 'docs/a.mdother folder']);
    expect(button('Compare with Claude')).toBeUndefined();
  });

  it('noemt de hotspots onder de bestanden van de merge, als waarschuwing en met de reden', async () => {
    const files = [
      hotspot({ path: 'src/busy.go', risk: RiskLevel.RiskHigh, reasons: ['changed in 24 commits', '6 authors'] }),
      hotspot({ path: 'src/calm.go', risk: RiskLevel.RiskMedium, reasons: ['3 fixes'] }),
    ];

    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { hotspots: { files, high: 1 } }));

    await open();

    expect(panel()?.textContent).toContain('2 hotspots in this merge, 1 high');
    expect(texts('.dossier__scope')).toEqual(['src/busy.gohigh: changed in 24 commits, 6 authors', 'src/calm.gomedium: 3 fixes']);
  });

  it('laat de hotspots weg als de merge er geen raakt', async () => {
    await open();

    expect(panel()?.textContent).not.toContain('Hotspots');
  });

  it('opent het verhaal van de branch met de commits sinds de basis, alleen met een API-sleutel', async () => {
    await open({}, false);

    expect(button('Story')).toBeUndefined();

    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
    await open({}, true);
    button('Story')?.click();
    await vi.waitFor(async () => {
      await settle();
      expect(document.querySelector('#story-title')?.textContent).toContain('Story of agent/one');
    });
  });

  it('laat Claude op verzoek de opdracht naast de diff leggen, en toont de twee lijsten', async () => {
    backend.checkDossierScope.mockResolvedValue({
      summary: 'One file is unrelated.',
      belongs: [{ file: 'src/a.go', why: 'The fix.' }],
      outside: [{ file: 'src/b.go', why: 'Unrelated refactor.' }],
    });

    await open({}, true);

    expect(backend.checkDossierScope).not.toHaveBeenCalled();
    button('Compare with Claude')?.click();
    await vi.waitFor(() => expect(panel()?.textContent).toContain('Claude: One file is unrelated.'));

    expect(backend.checkDossierScope).toHaveBeenCalledWith(REPOSITORY.root, path);
    expect(texts('.dossier__scope')).toEqual(['src/b.goUnrelated refactor.', 'src/a.goThe fix.']);
    expect(button('Compare again')).toBeDefined();
  });

  it('toont een bewaard oordeel van Claude zonder hem opnieuw te vragen, en zegt dat het over een eerdere stand gaat', async () => {
    backend.savedDossierScope.mockResolvedValue({
      check: { summary: 'Old judgement.', belongs: [], outside: [{ file: 'src/b.go', why: 'Unrelated.' }] },
      head: 'abc123',
      at: new Date('2026-11-27T10:00:00Z'),
      current: false,
    });

    await open({}, true);

    expect(panel()?.textContent).toContain('Claude: Old judgement.');
    expect(panel()?.textContent).toContain('Saved judgement from');
    expect(panel()?.textContent).toContain('for an earlier state of this branch');
    expect(backend.checkDossierScope).not.toHaveBeenCalled();
    expect(button('Compare again')).toBeDefined();
  });

  it('zegt bij een bewaard oordeel dat nog klopt niet dat het verouderd is', async () => {
    backend.savedDossierScope.mockResolvedValue({
      check: { summary: 'Fine.', belongs: [], outside: [] },
      head: 'abc123',
      at: new Date('2026-11-27T10:00:00Z'),
      current: true,
    });

    await open({}, true);

    expect(panel()?.textContent).toContain('Saved judgement from');
    expect(panel()?.textContent).not.toContain('earlier state');
  });

  it('haalt het bewaarde oordeel niet op als er geen opdracht is', async () => {
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { requests: [] }));

    await open({}, true);

    expect(backend.savedDossierScope).not.toHaveBeenCalled();
  });

  it('breekt het dossier niet als het bewaarde oordeel niet te lezen is', async () => {
    backend.savedDossierScope.mockRejectedValue(new AppError('internal', 'disk'));

    await open({}, true);

    expect(button('Compare with Claude')).toBeDefined();
    expect(panel()?.textContent).not.toContain('Saved judgement');
  });

  it('noteert de bestanden buiten de opdracht als afwijzing in de leerlus', async () => {
    backend.checkDossierScope.mockResolvedValue({
      summary: 'One file is unrelated.',
      belongs: [],
      outside: [{ file: 'src/b.go', why: 'Unrelated refactor.' }],
    });

    await open({}, true);

    expect(panel()?.textContent).not.toContain('as a rejection');
    button('Compare with Claude')?.click();
    await vi.waitFor(() => expect(button('Note 1 outside file as a rejection')).toBeDefined());

    button('Note 1 outside file as a rejection')?.click();

    await vi.waitFor(() => expect(backend.noteScopeRejection).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', ['src/b.go'], ''));
    await vi.waitFor(() => expect(panel()?.textContent).toContain('Noted: these files count in Lessons.'));
    expect(button('Note 1 outside file as a rejection')).toBeUndefined();
  });

  it('heeft geen knop zonder opdracht: dan valt er niets te vergelijken', async () => {
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { requests: [] }));

    await open({}, true);

    expect(button('Compare with Claude')).toBeUndefined();
  });

  it('heeft geen knop zonder API-sleutel', async () => {
    await open({}, false);

    expect(button('Compare with Claude')).toBeUndefined();
  });

  it('zegt het als de vergelijking met Claude mislukt', async () => {
    backend.checkDossierScope.mockRejectedValueOnce(new AppError('assistant_problem', 'overloaded: try later'));

    await open({}, true);
    button('Compare with Claude')?.click();

    await vi.waitFor(() => expect(panel()?.textContent).toContain('Claude could not compare them'));
  });

  it('test in de wachtrij opnieuw met een ander bericht, want dat is een andere commit', async () => {
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: queueItem('one'), message: "Merge branch 'agent/one'" }));

    const { choice } = await open({ queued: true });

    await type('Better words');
    expect(button('Merge into main')).toBeUndefined();
    expect(panel()?.textContent).toContain('a different message makes a new trial merge, and the tests run again');
    button('Retest with this message')?.click();

    await expect(choice).resolves.toEqual({ action: 'retest', message: 'Better words' });
  });

  it('gaat in de wachtrij terug van een eigen bericht naar het voorstel', async () => {
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: queueItem('one', { message: 'Mine' }), message: 'Mine', customMessage: true }));

    const { choice } = await open({ queued: true });

    expect(texts('.dossier__source')).toEqual(['Your own message, in the tested trial merge. Use the suggested message']);
    button('Use the suggested message')?.click();

    await expect(choice).resolves.toEqual({ action: 'retest', message: '' });
  });

  it('merget ook zonder dossier: met het bericht van git, of in de wachtrij met dat van de proef-merge', async () => {
    backend.mergeDossier.mockRejectedValue(new AppError('git_failed', 'boom'));

    const { choice: direct } = await open({}, true);

    expect(panel()?.querySelector('.dialog__error')?.textContent).toContain('The dossier could not be loaded');
    expect(field()?.value).toBe("Merge branch 'agent/one'");
    expect(backend.suggestMergeMessage).not.toHaveBeenCalled();
    button('Merge into main')?.click();
    await expect(direct).resolves.toEqual({ action: 'merge', message: "Merge branch 'agent/one'" });

    const { choice: queued } = await open({ queued: true });

    expect(field()).toBeNull();
    expect(panel()?.textContent).toContain('The tested trial merge lands with its own message.');
    button('Merge into main')?.click();
    await expect(queued).resolves.toEqual({ action: 'merge', message: '' });
  });

  it('toont de tests bij de diff met hun reden, en draait ze alleen op verzoek, zonder de volledige set te beloven', async () => {
    backend.relatedTests.mockResolvedValue({
      tests: [
        { path: 'pkg/parser_test.go', reasons: [{ kind: 'name', source: 'pkg/parser.go', commits: 0 }], runnable: true },
        { path: 'web/app.spec.ts', reasons: [{ kind: 'co-change', source: 'web/app.ts', commits: 12 }], runnable: false },
      ],
      more: 0,
      command: 'go test ./pkg',
      unrunnable: 1,
    });
    backend.runRelatedTests.mockResolvedValue({ command: 'go test ./pkg', exitCode: 1, passed: false, timedOut: false, durationMs: 5, output: 'FAIL pkg', unrunnable: 1 });
    await open();
    await vi.waitFor(() => expect(backend.relatedTests).toHaveBeenCalled());
    await settle();

    expect(texts('.related__test')).toEqual(['pkg/parser_test.goname matches parser.go', 'web/app.spec.tschanged with app.ts in 12 commits']);
    expect(panel()?.textContent).toContain('2 tests, 1 can be run here');
    expect(panel()?.textContent).toContain('The full test run stays the last gate');
    expect(backend.runRelatedTests).not.toHaveBeenCalled();

    button('Run these')?.click();
    await vi.waitFor(() => expect(backend.runRelatedTests).toHaveBeenCalledWith(REPOSITORY.root, path));
    await settle();

    expect(panel()?.textContent).toContain('Quick round failed (exit code 1)');
    expect(panel()?.textContent).toContain('This is not the full run; 1 of the tests above were not run.');
    expect(panel()?.querySelector('.related__output')?.textContent).toBe('FAIL pkg');
  });

  it('laat de sectie weg zonder tests', async () => {
    await open();
    await vi.waitFor(() => expect(backend.relatedTests).toHaveBeenCalled());
    await settle();

    expect(panel()?.textContent).not.toContain('Tests that touch this diff');
  });

  it('laat de knop weg als er niets te draaien valt', async () => {
    backend.relatedTests.mockResolvedValue({
      tests: [{ path: 'web/app.spec.ts', reasons: [{ kind: 'changed', source: '', commits: 0 }], runnable: false }],
      more: 0,
      command: '',
      unrunnable: 1,
    });
    await open();
    await vi.waitFor(() => expect(backend.relatedTests).toHaveBeenCalled());
    await settle();

    expect(panel()?.textContent).toContain('changed in this branch');
    expect(button('Run these')).toBeUndefined();
  });

  it('zet elke controle op één regel met de uitkomst, telt ze in de kop, en klapt er één tegelijk open', async () => {
    const item = queueItem('one', {
      state: QueueState.QueueReady,
      test: { command: 'npm test', passed: false, exitCode: 1, timedOut: false, output: '', checkoutMs: 0, durationMs: 4_000, wsl: false, distro: '', quick: false },
    });

    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: item, message: "Merge branch 'agent/one'" }));
    await open({ queued: true });

    // De wachtrij faalde: een probleem, bovenaan en open; de rest dicht.
    expect(texts('.check__toggle .check__heading')).toEqual(['Why', 'Merge queue', 'Coverage of the diff', 'Secrets', 'Check the tests']);
    expect(texts('.dossier__count')).toEqual(['1 problem', '1 done', '3 not run']);
    const queue = [...(panel()?.querySelectorAll<HTMLElement>('app-dossier-check') ?? [])].find((check) => check.textContent?.includes('Merge queue'));

    expect(queue?.style.order).toBe('-2');
    expect(queue?.querySelector('.check__toggle')?.getAttribute('aria-expanded')).toBe('true');
    expect(texts('.check__toggle[aria-expanded="true"] .check__heading')).toEqual(['Merge queue']);

    // Een andere openen sluit de eerste; nog een klik sluit hem weer.
    const why = panel()?.querySelector<HTMLButtonElement>('.check__toggle') as HTMLButtonElement;

    why.click();
    await settle();
    expect(texts('.check__toggle[aria-expanded="true"] .check__heading')).toEqual(['Why']);
    why.click();
    await settle();
    expect(texts('.check__toggle[aria-expanded="true"] .check__heading')).toEqual([]);
  });

  it('houdt het bericht op één regel tot de gebruiker het wil veranderen', async () => {
    await open();

    expect(field()?.rows).toBe(1);
    button('Edit')?.click();
    await settle();
    expect(field()?.rows).toBe(7);
    expect(button('Edit')).toBeUndefined();
  });

  it('vat samen wat de merge binnenbrengt', () => {
    expect(dossierSummary(mergeDossier('one', { more: 99, files: 1, insertions: 0, deletions: 7 }))).toBe('101 commits · 1 file · +0 −7');
  });
});
