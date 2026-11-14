import { TestBed } from '@angular/core/testing';

import { AssistantStore } from '../../core/state/assistant-store';
import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, ConflictKind, OperationKind, Severity } from '../../core/wails/backend';
import { assistantStatus, createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { CommitPanel } from './commit-panel';

describe('CommitPanel tijdens een bewerking', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(CommitPanel);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('begint een merge met het voorgestelde bericht en commit ook zonder wijzigingen', async () => {
    backend.status.mockResolvedValue(status([], undefined, runningOperation({ message: "Merge branch 'feature'\n\nMet een toelichting." })));

    const root = await render();
    const submit = root.querySelector<HTMLButtonElement>('.commit__button');

    expect(root.querySelector<HTMLInputElement>('input[type="text"]')?.value).toBe("Merge branch 'feature'");
    expect(root.querySelector('textarea')?.value).toBe('Met een toelichting.');
    expect(root.querySelector<HTMLInputElement>('input[type="checkbox"]')?.disabled).toBe(true);
    expect(submit?.textContent).toBe('Merge committen');
    expect(submit?.disabled).toBe(false);

    submit?.click();
    await vi.waitFor(() => expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, "Merge branch 'feature'\n\nMet een toelichting.", false));
  });

  it('haalt het voorstel weer weg als de merge via de balk is afgerond, maar laat eigen tekst staan', async () => {
    backend.status.mockResolvedValue(status([], undefined, runningOperation()));

    const root = await render();
    const input = root.querySelector<HTMLInputElement>('input[type="text"]');

    expect(input?.value).toBe("Merge branch 'feature'");

    backend.status.mockResolvedValue(status([]));
    await TestBed.inject(ChangesStore).refresh();
    await vi.waitFor(() => expect(input?.value).toBe(''));

    // Een tweede merge, waarin de gebruiker het bericht aanpast.
    backend.status.mockResolvedValue(status([], undefined, runningOperation({ commit: 'e'.repeat(40) })));
    await TestBed.inject(ChangesStore).refresh();
    await vi.waitFor(() => expect(input?.value).toBe("Merge branch 'feature'"));

    if (input !== null) {
      input.value = 'Eigen bericht';
      input.dispatchEvent(new Event('input'));
    }

    backend.status.mockResolvedValue(status([]));
    await TestBed.inject(ChangesStore).refresh();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(input?.value).toBe('Eigen bericht');
  });

  it('commit een merge pas als alle conflicten weg zijn', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { conflict: ConflictKind.ConflictBothModified })], undefined, runningOperation()));

    const root = await render();

    expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(true);
  });

  it('is geblokkeerd tijdens een rebase', async () => {
    backend.status.mockResolvedValue(
      status([file('a.txt', { staged: ChangeKind.ChangeModified })], undefined, runningOperation({ kind: OperationKind.OperationRebase, message: '' })),
    );

    const root = await render();

    expect(root.querySelector('.commit__note')?.textContent).toContain('balk bovenaan');
    expect(root.querySelector<HTMLFieldSetElement>('fieldset')?.disabled).toBe(true);
    expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(true);
  });
});

describe('CommitPanel met een voorstel van Claude', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();
    await vi.waitFor(() => expect(TestBed.inject(AssistantStore).status()).not.toBeNull());

    const fixture = TestBed.createComponent(CommitPanel);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function suggestButton(root: HTMLElement): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Voorstel van Claude'));
  }

  it('vult het bericht met het voorstel', async () => {
    backend.suggestCommitMessage.mockResolvedValue({ summary: 'Pas a.txt aan', description: 'Omdat het moest.' });

    const root = await render();

    suggestButton(root)?.click();

    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('input[type="text"]')?.value).toBe('Pas a.txt aan'));
    expect(root.querySelector('textarea')?.value).toBe('Omdat het moest.');
    expect(backend.suggestCommitMessage).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('zegt in gewone woorden waarom het niet lukte', async () => {
    backend.suggestCommitMessage.mockRejectedValue(new AppError('assistant_problem', 'offline: dial tcp'));

    const root = await render();

    suggestButton(root)?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('Geen verbinding met api.anthropic.com'));
  });

  it('toont de review met de bevindingen, en Bekijken kiest het bestand', async () => {
    backend.reviewStaged.mockResolvedValue({
      summary: 'Past a.txt aan.',
      findings: [{ severity: Severity.SeverityWarning, file: 'a.txt', line: 3, message: 'Er staat nog een console.log in.' }],
    });

    const root = await render();

    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Review door Claude'))?.click();

    await vi.waitFor(() => expect(document.querySelector('.finding__message')?.textContent).toBe('Er staat nog een console.log in.'));
    expect(document.querySelector('.finding__severity')?.textContent).toBe('Let op');
    expect(document.querySelector('.finding__place')?.textContent).toBe('a.txt:3');

    [...document.querySelectorAll<HTMLButtonElement>('.review button')].find((b) => b.textContent?.trim() === 'Bekijken')?.click();
    await vi.waitFor(() => expect(TestBed.inject(ChangesStore).selection()).toEqual({ path: 'a.txt', area: 'staged' }));
  });

  it('toont de knop niet zonder sleutel', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false }));

    const root = await render();

    expect(suggestButton(root)).toBeUndefined();
  });
});
