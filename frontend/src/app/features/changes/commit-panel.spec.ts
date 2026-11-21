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
    expect(submit?.textContent).toBe('Commit merge');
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

    expect(root.querySelector('.commit__note')?.textContent).toContain('bar at the top');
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

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Suggest with Claude'));
  }

  it('vult het bericht met het voorstel', async () => {
    backend.suggestCommitMessage.mockResolvedValue({ summary: 'Pas a.txt aan', description: 'Omdat het moest.', provider: 'claude', model: 'claude-haiku-5-5' });

    const root = await render();

    suggestButton(root)?.click();

    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('input[type="text"]')?.value).toBe('Pas a.txt aan'));
    expect(root.querySelector('textarea')?.value).toBe('Omdat het moest.');
    expect(backend.suggestCommitMessage).toHaveBeenCalledWith(REPOSITORY.root);
  });

  describe('met een lokaal model voor de kleine dingen', () => {

    beforeEach(() => {
      backend.assistantStatus.mockResolvedValue(
        assistantStatus({
          hasKey: false,
          smallThings: { provider: 'local', endpoint: 'http://127.0.0.1:11434', model: 'qwen2.5-coder', remote: false, remoteConfirmed: false, host: '127.0.0.1:11434' },
        }),
      );
    });

    function localButton(root: HTMLElement): HTMLButtonElement | undefined {

      return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Suggest with local model'));
    }

    it('werkt zonder Claude-sleutel, zegt dat de kwaliteit lager kan zijn en wie het bericht schreef', async () => {
      backend.suggestCommitMessage.mockResolvedValue({ summary: 'Pas a.txt aan', description: '', provider: 'local', model: 'qwen2.5-coder' });

      const root = await render();

      expect(suggestButton(root)).toBeUndefined();
      expect(root.querySelector('.commit__provider')?.textContent).toContain('quality can be lower');
      expect(localButton(root)?.title).toContain('127.0.0.1:11434');
      expect([...root.querySelectorAll('button')].some((b) => b.textContent?.includes('Claude review'))).toBe(false);

      localButton(root)?.click();

      await vi.waitFor(() => expect(root.textContent).toContain('Suggested by the local model qwen2.5-coder'));
    });

    it('geeft een fout van het lokale model weer zonder terugval op Claude', async () => {
      backend.suggestCommitMessage.mockRejectedValue(new AppError('assistant_local_problem', 'unreachable: dial tcp'));

      const root = await render();

      localButton(root)?.click();

      await vi.waitFor(() => expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('local model could not be reached'));
      expect(backend.sendCommitMessage).not.toHaveBeenCalled();
    });
  });

  it('zegt in gewone woorden waarom het niet lukte', async () => {
    backend.suggestCommitMessage.mockRejectedValue(new AppError('assistant_problem', 'offline: dial tcp'));

    const root = await render();

    suggestButton(root)?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('api.anthropic.com'));
  });

  it('toont de review met de bevindingen, en Bekijken kiest het bestand', async () => {
    backend.reviewStaged.mockResolvedValue({
      summary: 'Past a.txt aan.',
      findings: [{ severity: Severity.SeverityWarning, file: 'a.txt', line: 3, message: 'Er staat nog een console.log in.' }],
    });

    const root = await render();

    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Claude review'))?.click();

    await vi.waitFor(() => expect(document.querySelector('.finding__message')?.textContent).toBe('Er staat nog een console.log in.'));
    expect(document.querySelector('.finding__severity')?.textContent).toBe('Warning');
    expect(document.querySelector('.finding__place')?.textContent).toBe('a.txt:3');

    [...document.querySelectorAll<HTMLButtonElement>('.review button')].find((b) => b.textContent?.trim() === 'View')?.click();
    await vi.waitFor(() => expect(TestBed.inject(ChangesStore).selection()).toEqual({ path: 'a.txt', area: 'staged' }));
  });

  describe('Show what is sent', () => {

    function mockPreview(confirm: boolean): void {

      backend.previewCommitMessage.mockResolvedValue({
        prompt: {
          id: 'p1',
          function: 'commit_message',
          label: 'commit message',
          model: 'claude-haiku-5-5',
          provider: 'claude',
          destination: 'api.anthropic.com',
          remote: false,
          system: 'Write a message.',
          parts: [
            { id: 'diff', label: 'Staged diff', text: 'Staged diff:', optional: false, redactions: 0 },
            { id: 'file:0', label: 'a.txt', text: '+drie', optional: true, redactions: 0 },
            { id: 'file:1', label: 'b.txt', text: '+url = https://jan:<redacted>@github.com', optional: true, redactions: 1 },
          ],
        },
        confirm,
      });
    }

    function button(label: string): HTMLButtonElement | undefined {

      return [...document.querySelectorAll<HTMLButtonElement>('.sent button')].find((b) => b.textContent?.trim() === label);
    }

    function showButton(root: HTMLElement): HTMLButtonElement | undefined {

      return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Show what is sent'));
    }

    it('markeert wat is weggepoetst en stuurt zonder het doorgestreepte bestand', async () => {
      mockPreview(false);
      backend.sendCommitMessage.mockResolvedValue({ summary: 'Alleen a', description: '', provider: 'claude', model: 'claude-haiku-5-5' });

      const root = await render();

      showButton(root)?.click();

      await vi.waitFor(() => expect(document.querySelector('.sent')).not.toBeNull());
      expect(document.querySelector('mark, .sent__redacted')?.textContent).toBe('<redacted>');
      expect(backend.sendCommitMessage).not.toHaveBeenCalled();

      // Het tweede bestand doorstrepen: het eerste vinkje is a.txt, het tweede b.txt.
      document.querySelectorAll<HTMLInputElement>('.sent__part input[type="checkbox"]')[1].click();
      button('Send to Claude')?.click();

      await vi.waitFor(() => expect(backend.sendCommitMessage).toHaveBeenCalledWith(REPOSITORY.root, 'p1', ['file:1']));
      await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('input[type="text"]')?.value).toBe('Alleen a'));
    });

    it('gooit de preview weg bij annuleren en verstuurt niets', async () => {
      mockPreview(false);

      const root = await render();

      showButton(root)?.click();
      await vi.waitFor(() => expect(button('Cancel')).toBeDefined());
      button('Cancel')?.click();

      await vi.waitFor(() => expect(backend.discardPreview).toHaveBeenCalledWith('p1'));
      expect(backend.sendCommitMessage).not.toHaveBeenCalled();
    });

    it('toont bij Suggest eerst het venster als de repository bevestiging vraagt', async () => {
      mockPreview(true);
      backend.confirmBeforeSending.mockResolvedValue(true);

      const root = await render();

      suggestButton(root)?.click();

      await vi.waitFor(() => expect(document.querySelector('.sent')).not.toBeNull());
      expect(backend.suggestCommitMessage).not.toHaveBeenCalled();
    });
  });

  it('toont de knop niet zonder sleutel', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false }));

    const root = await render();

    expect(suggestButton(root)).toBeUndefined();
  });
});
