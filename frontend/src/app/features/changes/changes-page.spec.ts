import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { ChangesPage } from './changes-page';

describe('ChangesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(
      status([
        file('README.md', { staged: ChangeKind.ChangeModified }),
        file('src/a.ts', { unstaged: ChangeKind.ChangeModified }),
        file('nieuw.txt', { unstaged: ChangeKind.ChangeUntracked }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(ChangesPage);

    await fixture.whenStable();
    await vi.waitFor(() => expect(backend.diff).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  // Regressie: twee Aria-listboxen in follow-modus pakten elkaar de selectie af (NG0103).
  it('rendert beide lijsten zonder dat ze om de selectie vechten', async () => {
    const errors = vi.spyOn(console, 'error');

    const root = await render();

    expect(errors).not.toHaveBeenCalled();
    expect(root.querySelectorAll('[role="option"]')).toHaveLength(3);
    expect(root.querySelector('[aria-selected="true"]')?.getAttribute('data-path')).toBe('src/a.ts');
    expect(backend.diff).toHaveBeenCalledTimes(1);
  });

  it('kiest een bestand als het de focus krijgt', async () => {
    const root = await render();
    const readme = root.querySelector<HTMLElement>('[data-path="README.md"]');

    readme?.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await vi.waitFor(() => expect(backend.diff).toHaveBeenLastCalledWith(REPOSITORY.root, 'README.md', '', 'staged', false));
  });

  it('zet alleen bij een gestaged bestand een label boven de diff, niet bij de werkmap', async () => {
    const root = await render();

    expect(root.querySelector('.panel__path')?.textContent).toContain('src/a.ts');
    expect(root.querySelector('.panel__label')).toBeNull();

    root.querySelector<HTMLElement>('[data-path="README.md"]')?.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await vi.waitFor(() => expect(root.querySelector('.panel__label')?.textContent?.trim()).toBe('Gestaged'));
  });

  it('staget met de knop in de regel', async () => {
    const root = await render();
    const button = root.querySelector<HTMLButtonElement>('[data-path="nieuw.txt"] button[aria-label="Stagen"]');

    button?.click();

    await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['nieuw.txt']));
  });

  describe('regels', () => {
    beforeEach(() => {
      backend.diff.mockResolvedValue(TWO_HUNKS);
      // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
      vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    });

    afterEach(() => {
      vi.restoreAllMocks();
      document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
    });

    async function renderDiff(): Promise<HTMLElement> {

      const root = await render();

      await vi.waitFor(() => expect(root.querySelectorAll('[data-line-key]').length).toBeGreaterThan(0));

      return root;
    }

    function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

      return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
    }

    it('staget gekozen regels via de werkbalk', async () => {
      const root = await renderDiff();

      expect(root.querySelector('.lines--hint')).not.toBeNull();
      root.querySelector<HTMLElement>('[data-line-key="1:1"]')?.click();
      await vi.waitFor(() => expect(root.querySelector('.lines__count')?.textContent).toBe('1 regel gekozen'));

      button(root, 'Stagen')?.click();

      await vi.waitFor(() => expect(backend.stageLines).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.ts', [{ hunk: 1, header: '@@ -20,2 +20,3 @@', lines: [1] }]));
    });

    it('vraagt het eerst voordat een hunk wordt weggegooid', async () => {
      const root = await renderDiff();

      root.querySelectorAll<HTMLButtonElement>('.diff__hunk-action')[1].click();
      await vi.waitFor(() => expect(document.querySelector('.confirm__title')?.textContent).toBe('Regels weggooien?'));
      expect(backend.discardLines).not.toHaveBeenCalled();

      button(document.querySelector('.confirm') ?? document, 'Weggooien')?.click();
      await vi.waitFor(() => expect(backend.discardLines).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.ts', [{ hunk: 0, header: '@@ -1,3 +1,3 @@', lines: [1, 2] }]));
    });
  });
});
