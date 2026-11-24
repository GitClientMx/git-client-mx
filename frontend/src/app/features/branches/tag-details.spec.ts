import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { SignatureReason, SignatureState, TagInfo } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signature } from '../../testing/fake-signing';
import { BranchesPage } from './branches-page';

/** Details… van een tag, en Create tag… in Branches. */
describe('Tags in BranchesPage', () => {
  let backend: FakeBackend;

  const signedTag: TagInfo = { name: 'v2.0', commit: 'c'.repeat(40), subject: 'Release 2', commitTime: new Date('2026-11-14T12:00:00Z'), annotated: true, signed: 'ssh' };

  beforeEach(() => {
    backend = createFakeBackend();
    backend.branches.mockImplementation(() => {
      const list = branchList();

      return Promise.resolve({ ...list, tags: [...list.tags, signedTag] });
    });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(BranchesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row__name').length).toBeGreaterThan(0));

    return root;
  }

  function item(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.menu__item')].find((b) => b.querySelector('span')?.textContent?.trim() === label);
  }

  /** Branches of Tags. */
  async function show(root: HTMLElement, view: 'Branches' | 'Tags'): Promise<void> {

    [...root.querySelectorAll<HTMLButtonElement>('[role="radio"]')].find((radio) => radio.textContent?.trim().startsWith(view))?.click();
    await vi.waitFor(() => expect(root.querySelector('.head__title')?.textContent).toBe(view));
  }

  /** Kiest de rij (een tag in Tags, anders een branch), en opent ⋯ in het dossier rechts. */
  async function openMenu(root: HTMLElement, name: string): Promise<void> {

    if (name.startsWith('v')) {
      await show(root, 'Tags');
    }

    const row = [...root.querySelectorAll<HTMLElement>('.row')].find((r) => r.querySelector('.row__label')?.textContent?.trim() === name);

    row?.querySelector<HTMLButtonElement>('.row__main')?.click();
    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe(name));
    root.querySelector<HTMLButtonElement>('.dossier__more')?.click();
    await vi.waitFor(() => expect(document.querySelector('.menu')).not.toBeNull());
  }

  async function dialogWith(text: string): Promise<HTMLElement> {

    return vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.cdk-dialog-container');

      expect(found?.textContent).toContain(text);

      return found as HTMLElement;
    });
  }

  async function submitName(dialog: HTMLElement, value: string): Promise<void> {

    const name = dialog.querySelector<HTMLInputElement>('#tag-name') as HTMLInputElement;

    name.value = value;
    name.dispatchEvent(new Event('input'));
    await Promise.resolve();
    dialog.querySelector<HTMLFormElement>('form')?.dispatchEvent(new Event('submit', { cancelable: true }));
  }

  it('toont de details van een ondertekende tag: bericht, tagger, handtekening en eigen sleutel', async () => {
    backend.tagDetails.mockResolvedValue({
      name: 'v2.0',
      commit: 'c'.repeat(40),
      subject: 'Release 2',
      annotated: true,
      signed: 'ssh',
      message: 'Release 2\n\nMet uitleg',
      taggerName: 'Jan',
      taggerEmail: 'jan@example.invalid',
      taggerTime: new Date('2026-11-14T12:00:00Z'),
    });
    backend.tagSignatures.mockResolvedValue({
      'v2.0': signature({ state: SignatureState.SignatureVerified, signer: 'jan@example.invalid', key: 'SHA256:abc', ownKey: 'id_ed25519' }),
    });

    const root = await render();

    await openMenu(root, 'v2.0');
    item('Details…')?.click();

    const dialog = await dialogWith('Signed and verified');
    const text = dialog.textContent?.replace(/\s+/g, ' ') ?? '';

    expect(backend.tagDetails).toHaveBeenCalledWith(REPOSITORY.root, 'v2.0');
    expect(text).toContain('ccccccc Release 2');
    expect(text).toContain('Jan');
    expect(text).toContain('Met uitleg');
    expect(text).toContain('SSH');
    expect(text).toContain('SHA256:abc');
    expect(text).toContain('Yes, id_ed25519');
  });

  it('zegt bij een niet-geverifieerde tag waarom, en bij een lichte tag dat er geen bericht is', async () => {
    backend.tagDetails.mockImplementation((_root, name) =>
      Promise.resolve(
        name === 'v1.0'
          ? { name, commit: 'b'.repeat(40), subject: 'Release', annotated: false, signed: '', message: '', taggerName: '', taggerEmail: '', taggerTime: new Date(0) }
          : { name, commit: 'c'.repeat(40), subject: 'Release 2', annotated: true, signed: 'ssh', message: 'Release 2', taggerName: 'Jan', taggerEmail: '', taggerTime: new Date() },
      ),
    );
    backend.tagSignatures.mockResolvedValue({
      'v2.0': signature({ state: SignatureState.SignatureUnverified, reason: SignatureReason.ReasonNoAllowedSigners, signer: '', ownKey: '' }),
    });

    const root = await render();

    await openMenu(root, 'v2.0');
    item('Details…')?.click();

    const first = await dialogWith('allowed signers file');

    expect(first.textContent).toContain('Signed, not verified');
    expect(first.textContent).toContain('No');

    first.querySelector<HTMLButtonElement>('.button--primary')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')).toBeNull());

    await openMenu(root, 'v1.0');
    item('Details…')?.click();

    const second = await dialogWith('Lightweight');

    expect(second.textContent).toContain('Not signed.');
    expect(backend.tagSignatures).not.toHaveBeenCalledWith(REPOSITORY.root, ['v1.0']);
  });

  it('maakt met New tag een tag op HEAD, via dezelfde dialoog als Historie', async () => {
    const root = await render();

    await show(root, 'Tags');
    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'New tag…')?.click();

    const dialog = await dialogWith(`Create tag at ${REPOSITORY.head.commit.slice(0, 7)}`);

    await submitName(dialog, 'v3');

    await vi.waitFor(() =>
      expect(backend.createTag).toHaveBeenCalledWith(REPOSITORY.root, { name: 'v3', hash: REPOSITORY.head.commit, message: '', sign: false }),
    );
  });

  it('maakt met Create tag here… in het menu van een branch een tag op de tip van die branch', async () => {
    const root = await render();

    await openMenu(root, 'feature');
    item('Create tag here…')?.click();

    const dialog = await dialogWith('Create tag at ccccccc');

    await submitName(dialog, 'v4');

    await vi.waitFor(() => expect(backend.createTag).toHaveBeenCalledWith(REPOSITORY.root, { name: 'v4', hash: 'c'.repeat(40), message: '', sign: false }));
  });
});
