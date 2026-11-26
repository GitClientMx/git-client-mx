import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { ReproPhase } from '../../core/wails/backend';
import { reproState } from '../../testing/bisect-fixture';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { findWithScript } from './repro-dialog';

const GOOD = '1'.repeat(40);

describe('ReproDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), provideRouter([])] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function open(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    void findWithScript(TestBed.inject(Dialog), GOOD);
    await vi.waitFor(() => expect(document.querySelector('.repro')).not.toBeNull());
    await vi.waitFor(() => expect(backend.reproStatus).toHaveBeenCalled());

    return document.querySelector<HTMLElement>('.repro') as HTMLElement;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function type(selector: string, value: string): void {

    const field = document.querySelector<HTMLTextAreaElement | HTMLInputElement>(selector) as HTMLTextAreaElement;

    field.value = value;
    field.dispatchEvent(new Event('input'));
  }

  async function settle(): Promise<void> {

    TestBed.tick();
    await Promise.resolve();
    TestBed.tick();
  }

  it('vult de goede commit in en laat pas draaien na het script en de bevestiging', async () => {
    const root = await open();

    await vi.waitFor(() => expect(document.querySelector('#repro-script')).not.toBeNull());

    expect((document.querySelectorAll('.repro__commits input')[0] as HTMLInputElement).value).toBe(GOOD);
    expect(button(root, 'Run script')?.disabled).toBe(true);

    type('#repro-script', 'test ! -f bug.txt');
    await settle();
    expect(button(root, 'Run script')?.disabled).toBe(true);

    (root.querySelectorAll('input[type=checkbox]')[1] as HTMLInputElement).click();
    await settle();
    expect(button(root, 'Run script')?.disabled).toBe(false);
  });

  it('start met het script, de commits en de keuze om te bewaren, en zegt dat het met jouw rechten draait', async () => {
    const root = await open();

    await vi.waitFor(() => expect(document.querySelector('#repro-script')).not.toBeNull());

    expect(root.textContent).toContain('with your permissions');
    type('#repro-script', 'npm test');
    type('.repro__commits label:nth-child(2) input', 'feature');
    (root.querySelectorAll('input[type=checkbox]')[0] as HTMLInputElement).click();
    (root.querySelectorAll('input[type=checkbox]')[1] as HTMLInputElement).click();
    await settle();

    button(root, 'Run script')?.click();

    await vi.waitFor(() => expect(backend.runRepro).toHaveBeenCalledWith(REPOSITORY.root, 'npm test', 'feature', GOOD, true, true));
  });

  it('toont de voortgang van een lopende zoektocht en breekt hem af', async () => {
    backend.reproStatus.mockResolvedValue(reproState());
    const root = await open();

    await vi.waitFor(() => expect(root.querySelector('.dialog__message')?.textContent).toContain('the script ran on 2 commits, about 1 step left'));
    expect(button(root, 'Hide')).toBeDefined();

    button(root, 'Cancel search')?.click();

    await vi.waitFor(() => expect(backend.cancelRepro).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('toont de schuldige commit met de vraag en aanpak, en opent hem in Historie', async () => {
    const hash = '5'.repeat(40);

    backend.reproStatus.mockResolvedValue(
      reproState({
        phase: ReproPhase.ReproFound,
        running: false,
        snapshot: 'abc',
        culprit: {
          hash,
          subject: 'Cache the export',
          author: 'Test',
          date: '2026-11-21T10:00:00Z',
          intents: [{ request: 'Make the export faster', approach: 'Added a cache' }],
        },
      }),
    );
    const showCommit = vi.spyOn(TestBed.inject(FileNavigation), 'showCommit').mockResolvedValue();
    const root = await open();

    await vi.waitFor(() => expect(root.querySelector('.repro__culprit')?.textContent).toContain('5555555 Cache the export'));
    expect(root.querySelector('.repro__culprit')?.textContent).toContain('Request: Make the export faster');
    expect(root.querySelector('.repro__culprit')?.textContent).toContain('Approach: Added a cache');
    expect(root.textContent).toContain('The temporary script was removed.');
    expect(root.textContent).toContain('A snapshot of your working folder was taken first');

    button(root, 'Show commit')?.click();

    expect(showCommit).toHaveBeenCalledWith(hash);
  });

  it('zegt waarom een zoektocht stopte, en New search wist de uitkomst', async () => {
    backend.reproStatus.mockResolvedValue(
      reproState({ phase: ReproPhase.ReproFailed, running: false, problem: "The script succeeds on the bad commit 9999999, so it doesn't reproduce the problem there." }),
    );
    const root = await open();

    await vi.waitFor(() => expect(root.querySelector('.dialog__message')?.textContent).toContain("doesn't reproduce the problem"));

    button(root, 'New search')?.click();

    await vi.waitFor(() => expect(backend.dismissRepro).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('vraagt een agent om een script bij een symptoom, met de goede en foute commit', async () => {
    backend.startReproWriter.mockResolvedValue({ paths: [], name: 'repro-20261126-120000', task: 'Write a reproduction script' });
    const root = await open();

    await vi.waitFor(() => expect(document.querySelector('#repro-symptom')).not.toBeNull());

    expect(button(root, 'Let an agent write the script')?.disabled).toBe(true);

    type('#repro-symptom', 'The export has empty lines');
    type('.repro__commits label:nth-child(2) input', 'feature');
    await settle();

    expect(button(root, 'Let an agent write the script')?.disabled).toBe(false);

    button(root, 'Let an agent write the script')?.click();

    await vi.waitFor(() => expect(backend.startReproWriter).toHaveBeenCalledWith(REPOSITORY.root, 'The export has empty lines', 'feature', GOOD));
  });

  it('zet het script van de agent in het veld en vraagt opnieuw om bevestiging', async () => {
    backend.reproWriterState.mockResolvedValue({
      phase: 'finished',
      started: new Date(0),
      bad: '2'.repeat(40),
      good: GOOD,
      status: null,
      result: { script: 'test ! -f bug.txt\n', problem: '', report: 'Checks the bug file.', finished: new Date(0) },
    });
    const root = await open();

    await vi.waitFor(() => expect(document.querySelector<HTMLTextAreaElement>('#repro-script')?.value).toBe('test ! -f bug.txt\n'));
    await settle();

    // De agent mag niets laten draaien: de gebruiker bevestigt zelf.
    expect(root.textContent).toContain('Read it before you run it.');
    expect(button(root, 'Run script')?.disabled).toBe(true);
    expect(backend.runRepro).not.toHaveBeenCalled();
  });

  it('zegt waarom de agent geen script leverde en laat het veld leeg', async () => {
    backend.reproWriterState.mockResolvedValue({
      phase: 'finished',
      started: new Date(0),
      bad: '2'.repeat(40),
      good: GOOD,
      status: null,
      result: { script: '', problem: 'The agent wrote no script.', report: 'I could not make it fail.', finished: new Date(0) },
    });
    const root = await open();

    await vi.waitFor(() => expect(root.textContent).toContain('The agent wrote no script.'));

    expect(root.textContent).toContain('I could not make it fail.');
    expect((document.querySelector('#repro-script') as HTMLTextAreaElement).value).toBe('');
  });
});
