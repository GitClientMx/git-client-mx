import { TestBed } from '@angular/core/testing';

import { AssistantStore } from '../../core/state/assistant-store';
import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, ConflictKind, OperationKind, Severity } from '../../core/wails/backend';
import { assistantStatus, createFakeBackend, FakeBackend, file, HEAD, provideFakeBackend, REPOSITORY, runningOperation, smallThings, status } from '../../testing/fake-backend';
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
    // Tijdens een merge is er geen keuze waar het heen gaat: de commit rondt de merge af.
    expect(root.querySelector('.segmented')).toBeNull();
    expect(submit?.querySelector('.commit__button-label')?.textContent).toBe('Commit merge');
    expect(root.querySelector('.commit__what')?.textContent).toBe('This commit finishes the merge');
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

  it('leegt concept en keuze als een andere repository actief wordt', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));

    const root = await render();
    const input = root.querySelector<HTMLInputElement>('input[type="text"]');

    if (input !== null) {
      input.value = 'Bericht van A';
      input.dispatchEvent(new Event('input'));
    }

    root.querySelectorAll<HTMLButtonElement>('.segmented button')[1]?.click();
    await vi.waitFor(() => expect(root.querySelector('.commit__button-label')?.textContent).toContain('Amend'));

    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\projects\\other', name: 'other' });
    await TestBed.inject(RepositoryStore).open('C:\\projects\\other');
    TestBed.tick();

    await vi.waitFor(() => expect(input?.value).toBe(''));
    expect(root.querySelector('.commit__button-label')?.textContent).not.toContain('Amend');
  });

  it('commit een merge pas als alle conflicten weg zijn', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { conflict: ConflictKind.ConflictBothModified })], undefined, runningOperation()));

    const root = await render();

    expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(true);
    expect(root.querySelector('.commit__what')?.textContent).toBe('Resolve 1 conflict first');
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

    return root.querySelector<HTMLButtonElement>('button[aria-label="Write with Claude"]') ?? undefined;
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
          smallThings: smallThings({ provider: 'local', model: 'qwen2.5-coder' }),
        }),
      );
    });

    function localButton(root: HTMLElement): HTMLButtonElement | undefined {

      return root.querySelector<HTMLButtonElement>('button[aria-label="Write with the local model"]') ?? undefined;
    }

    it('werkt zonder Claude-sleutel, zegt dat de kwaliteit lager kan zijn en wie het bericht schreef', async () => {
      backend.suggestCommitMessage.mockResolvedValue({ summary: 'Pas a.txt aan', description: '', provider: 'local', model: 'qwen2.5-coder' });

      const root = await render();

      expect(suggestButton(root)).toBeUndefined();
      expect(root.querySelector('.commit__provider')?.textContent).toContain('quality can be lower');
      expect(localButton(root)?.title).toContain('127.0.0.1:11434');
      // Zonder sleutel geen controle door Claude.
      expect(root.querySelector('.check')).toBeNull();

      localButton(root)?.click();

      await vi.waitFor(() => expect(root.textContent).toContain('Written by the local model qwen2.5-coder'));
    });

    it('geeft een fout van het lokale model weer zonder terugval op Claude', async () => {
      backend.suggestCommitMessage.mockRejectedValue(new AppError('assistant_local_problem', 'unreachable: dial tcp'));

      const root = await render();

      localButton(root)?.click();

      await vi.waitFor(() => expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('local model could not be reached'));
      expect(backend.sendCommitMessage).not.toHaveBeenCalled();
    });
  });

  describe('met Mistral voor de kleine dingen', () => {

    beforeEach(() => {
      const base = smallThings({ provider: 'mistral' });

      backend.assistantStatus.mockResolvedValue(
        assistantStatus({
          hasKey: false,
          smallThings: { ...base, clouds: base.clouds.map((c) => (c.id === 'mistral' ? { ...c, hasKey: true, model: 'mistral-small-latest' } : c)) },
        }),
      );
    });

    function mistralButton(root: HTMLElement): HTMLButtonElement | undefined {

      return root.querySelector<HTMLButtonElement>('button[aria-label="Write with Mistral"]') ?? undefined;
    }

    it('werkt zonder Claude-sleutel en noemt Mistral en het model', async () => {
      backend.suggestCommitMessage.mockResolvedValue({ summary: 'Pas a.txt aan', description: '', provider: 'mistral', model: 'mistral-small-latest' });

      const root = await render();

      expect(suggestButton(root)).toBeUndefined();
      expect(mistralButton(root)?.title).toContain('api.mistral.ai');
      expect(root.querySelector('.commit__provider')?.textContent).toContain('Mistral (mistral-small-latest) can write this');

      mistralButton(root)?.click();

      await vi.waitFor(() => expect(root.textContent).toContain('Written by Mistral (mistral-small-latest)'));
    });

    it('zegt bij een account zonder abonnement wat er moet gebeuren, zonder terugval op Claude', async () => {
      backend.suggestCommitMessage.mockRejectedValue(new AppError('assistant_cloud_problem', 'Mistral: billing: 402 {"message":"You need a subscription"}'));

      const root = await render();

      mistralButton(root)?.click();

      await vi.waitFor(() => expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('no API plan or budget'));
      expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('Mistral console');
      expect(backend.sendCommitMessage).not.toHaveBeenCalled();
    });
  });

  it('zegt in gewone woorden waarom het niet lukte', async () => {
    backend.suggestCommitMessage.mockRejectedValue(new AppError('assistant_problem', 'offline: dial tcp'));

    const root = await render();

    suggestButton(root)?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__suggest-error')?.textContent).toContain('api.anthropic.com'));
  });

  it('zet de controle van Claude als bewijskaarten in het paneel, wat tegenhoudt eerst, en View kiest het bestand', async () => {
    backend.reviewStaged.mockResolvedValue({
      summary: 'Past a.txt aan.',
      findings: [
        { severity: Severity.SeverityInfo, file: '', line: 0, message: 'Een test erbij zou helpen.' },
        { severity: Severity.SeverityWarning, file: 'a.txt', line: 3, message: 'Er staat nog een console.log in.' },
      ], smells: [],
    });

    const root = await render();

    expect(root.querySelector('.check__title')?.textContent).toBe('Not checked yet');
    root.querySelector<HTMLButtonElement>('.check button')?.click();

    await vi.waitFor(() => expect(root.querySelectorAll('.finding')).toHaveLength(2));
    expect([...root.querySelectorAll('.finding .heading')].map((heading) => heading.textContent)).toEqual(['Warning in a.txt:3', 'Tip']);
    expect(root.querySelector('.finding .detail')?.textContent).toContain('Er staat nog een console.log in.');
    expect(root.querySelector('.check')).toBeNull();

    root.querySelector<HTMLButtonElement>('.finding button')?.click();
    await vi.waitFor(() => expect(TestBed.inject(ChangesStore).selection()).toEqual({ path: 'a.txt', area: 'staged' }));
  });

  it('zegt dat Claude niets vond als de controle schoon is', async () => {
    backend.reviewStaged.mockResolvedValue({ summary: 'Past a.txt aan.', findings: [], smells: [] });

    const root = await render();

    root.querySelector<HTMLButtonElement>('.check button')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-evidence-card .heading')?.textContent).toBe('Claude found nothing to flag'));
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
            { id: 'diff', label: 'Staged diff', text: 'Staged diff:', optional: false, redactions: 0, others: false },
            { id: 'file:0', label: 'a.txt', text: '+drie', optional: true, redactions: 0, others: false },
            { id: 'file:1', label: 'b.txt', text: '+url = https://jan:<redacted>@github.com', optional: true, redactions: 1, others: false },
          ],
        },
        confirm,
      });
    }

    function button(label: string): HTMLButtonElement | undefined {

      return [...document.querySelectorAll<HTMLButtonElement>('.sent button')].find((b) => b.textContent?.trim() === label);
    }

    function showButton(root: HTMLElement): HTMLButtonElement | undefined {

      return [...root.querySelectorAll<HTMLButtonElement>('.commit__link')].find((b) => b.textContent?.includes('What is sent'));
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

describe('CommitPanel: waar het heen gaat', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified }), file('b.txt', { staged: ChangeKind.ChangeAdded })]));
    backend.lastCommitMessage.mockResolvedValue('Add station search\n\nSearch by name.');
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

  function option(root: HTMLElement, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('.segmented__option')].find((b) => b.textContent?.trim() === label);
  }

  function type(root: HTMLElement, text: string): void {

    const input = root.querySelector<HTMLInputElement>('input.commit__title');

    input!.value = text;
    input!.dispatchEvent(new Event('input'));
  }

  it('zegt boven de knop wat er in de nieuwe commit gaat', async () => {
    const root = await render();

    expect(root.querySelector('[role="radio"][aria-checked="true"]')?.textContent?.trim()).toBe('New commit');
    expect(root.querySelector('.commit__what')?.textContent).toBe('2 files staged · write a summary to commit');

    type(root, 'Filter stations by line');

    await vi.waitFor(() => expect(root.querySelector('.commit__what')?.textContent).toBe('2 files go into a new commit on main'));
    expect(root.querySelector('.commit__count')?.textContent?.trim()).toBe('23 / 50');
    expect(root.querySelector('.commit__button-label')?.textContent).toBe('Commit to main');
  });

  it('neemt bij Last commit het bericht van die commit over en amendt', async () => {
    const root = await render();

    option(root, 'Last commit')?.click();

    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('input.commit__title')?.value).toBe('Add station search'));
    expect(root.querySelector('textarea')?.value).toBe('Search by name.');
    expect(root.querySelector('.commit__label')?.textContent).toBe('Message of 0123456');
    expect(root.querySelector('app-evidence-card .heading')?.textContent).toBe('0123456 Add station search');
    expect(root.querySelector('.commit__what')?.textContent).toBe('2 files are added to 0123456, with this message');
    expect(root.querySelector('.commit__button-label')?.textContent).toBe('Amend 0123456');

    root.querySelector<HTMLButtonElement>('.commit__button')?.click();

    await vi.waitFor(() => expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, 'Add station search\n\nSearch by name.', true));
  });

  it('zegt bij Last commit of die commit al op een remote staat, ook zonder upstream', async () => {
    backend.fixupPlan.mockResolvedValue({
      head: HEAD.commit,
      suggested: '',
      candidates: [{ hash: HEAD.commit, subject: 'Add station search', author: 'Test', date: new Date(), pushed: true, lines: 0 }],
    });

    const root = await render();

    option(root, 'Last commit')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-evidence-card .detail')?.textContent).toContain('Already on a remote'));
  });

  it('valt bij Last commit terug op de upstream als het plan niet lukt', async () => {
    backend.fixupPlan.mockRejectedValue(new AppError('nothing_to_commit', ''));
    backend.status.mockResolvedValue({ ...status([file('a.txt', { staged: ChangeKind.ChangeModified })]), upstream: 'origin/main', ahead: 0 });

    const root = await render();

    option(root, 'Last commit')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-evidence-card .detail')?.textContent).toContain('Already on origin/main'));
  });

  it('laat bij Earlier… geen bericht schrijven en kiest Absorb vooraf', async () => {
    const root = await render();

    option(root, 'Earlier…')?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__hint')?.textContent).toContain('keep their own message'));
    expect(root.querySelector('input.commit__title')).toBeNull();
    expect(root.querySelector<HTMLInputElement>('input[name="commit-earlier"]')?.checked).toBe(true);
    expect(root.querySelector('.commit__button-label')?.textContent).toBe('Show where they go…');
    expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(false);
  });

  it('zegt dat hij bezig is zolang het plan voor Earlier… loopt', async () => {
    backend.absorbPlan.mockReturnValue(new Promise(() => undefined));

    const root = await render();

    option(root, 'Earlier…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.commit__button-label')?.textContent).toBe('Show where they go…'));
    root.querySelector<HTMLButtonElement>('.commit__button')?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__button-label')?.textContent).toBe('Working out where they go…'));
    expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(true);
  });

  it('houdt de commit tegen bij een zeker geheim, maar niet bij een voorbeeld', async () => {
    const secret = { path: 'a.txt', line: 3, kind: 'GitHub token', masked: 'ghp_••••', low: false, key: 'k1', searchable: true, commit: '' };

    backend.scanSecrets.mockResolvedValue({ findings: [secret], dismissed: 0, partial: false });

    const root = await render();

    type(root, 'Filter stations by line');

    await vi.waitFor(() => expect(root.querySelector('.commit__what')?.textContent).toBe('Keep the secret out first, or mark it as not a secret'));
    expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(true);

    // Een nieuwe status (zoals na elke verversing in de app) laat de scan opnieuw lopen.
    backend.scanSecrets.mockResolvedValue({ findings: [{ ...secret, low: true }], dismissed: 0, partial: false });
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified }), file('b.txt', { staged: ChangeKind.ChangeAdded })]));
    await TestBed.inject(ChangesStore).refresh();

    await vi.waitFor(() => expect(root.querySelector<HTMLButtonElement>('.commit__button')?.disabled).toBe(false));
    expect(root.textContent).toContain('Probably an example');
  });
});
