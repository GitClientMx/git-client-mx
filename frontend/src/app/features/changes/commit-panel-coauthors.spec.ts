import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { CommitPanel } from './commit-panel';

describe('CommitPanel: sjabloon en mede-auteurs', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));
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

  function title(root: HTMLElement): HTMLInputElement {

    return root.querySelector<HTMLInputElement>('input.commit__title')!;
  }

  function addCoAuthor(root: HTMLElement, text: string): void {

    const input = root.querySelector<HTMLInputElement>('input.coauthors__input')!;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
  }

  it('vult een leeg bericht met het sjabloon', async () => {
    backend.commitTemplate.mockResolvedValue('feat: wat\n\n# Leg uit waarom');

    const root = await render();

    await vi.waitFor(() => expect(title(root).value).toBe('feat: wat'));
    expect(root.querySelector('textarea')?.value).toBe('# Leg uit waarom');
  });

  it('laat een merge-bericht (een concept) voorgaan op het sjabloon', async () => {
    backend.commitTemplate.mockResolvedValue('feat: wat');
    backend.status.mockResolvedValue(status([], undefined, runningOperation({ message: "Merge branch 'feature'" })));

    const root = await render();

    await vi.waitFor(() => expect(title(root).value).toBe("Merge branch 'feature'"));
  });

  it('laat het veld leeg zonder sjabloon', async () => {
    const root = await render();

    expect(title(root).value).toBe('');
  });

  it('stuurt mede-auteurs mee bij het committen en leegt ze daarna', async () => {
    const root = await render();

    title(root).value = 'Pair werk';
    title(root).dispatchEvent(new Event('input'));
    addCoAuthor(root, 'Ada Lovelace <ada@example.org>');
    await vi.waitFor(() => expect(root.querySelectorAll('.coauthors__item').length).toBe(1));

    root.querySelector<HTMLButtonElement>('.commit__button')?.click();

    await vi.waitFor(() =>
      expect(backend.commitWithCoAuthors).toHaveBeenCalledWith(REPOSITORY.root, 'Pair werk', false, false, [{ name: 'Ada Lovelace', email: 'ada@example.org', commits: 0 }]),
    );
    expect(backend.commit).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(root.querySelectorAll('.coauthors__item').length).toBe(0));
  });

  it('biedt de auteurs uit de geschiedenis aan en laat gekozen auteurs uit de lijst', async () => {
    backend.coAuthorSuggestions.mockResolvedValue([{ name: 'Grace Hopper', email: 'grace@example.org', commits: 12 }]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('#commit-coauthor-options option').length).toBe(1));
    addCoAuthor(root, 'Grace Hopper');
    await vi.waitFor(() => expect(root.querySelector('.coauthors__item')?.textContent).toContain('Grace Hopper'));
    await vi.waitFor(() => expect(root.querySelectorAll('#commit-coauthor-options option').length).toBe(0));
  });

  it('weigert een invoer zonder e-mailadres', async () => {
    const root = await render();

    addCoAuthor(root, 'Iemand zonder adres');

    await vi.waitFor(() => expect(root.querySelector('app-co-author-picker [role="alert"]')?.textContent).toContain('Name <email@example.org>'));
    expect(root.querySelectorAll('.coauthors__item').length).toBe(0);
  });

  it('haalt een mede-auteur weer weg', async () => {
    const root = await render();

    addCoAuthor(root, 'Ada Lovelace <ada@example.org>');
    await vi.waitFor(() => expect(root.querySelectorAll('.coauthors__item').length).toBe(1));
    root.querySelector<HTMLButtonElement>('.coauthors__remove')?.click();
    await vi.waitFor(() => expect(root.querySelectorAll('.coauthors__item').length).toBe(0));
  });
});
