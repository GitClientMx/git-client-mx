import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ApplyPreview } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { PatchActions } from './patch-actions';

const PATCH = 'diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1,2 @@\n een\n+twee\n';

function preview(overrides: Partial<ApplyPreview> = {}): ApplyPreview {

  return {
    files: [{ path: 'a.txt', oldPath: '', added: 1, deleted: 0, binary: false }],
    added: 1,
    deleted: 0,
    mailbox: false,
    subject: '',
    author: '',
    applies: true,
    canThreeWay: false,
    problem: '',
    ...overrides,
  };
}

describe('Apply patch', () => {
  let backend: FakeBackend;
  let actions: PatchActions;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    actions = TestBed.inject(PatchActions);
  });

  function dialogElement(): HTMLElement {

    return document.querySelector('.cdk-dialog-container') as HTMLElement;
  }

  function button(label: string): HTMLButtonElement {

    const found = [...dialogElement().querySelectorAll('button')].find((candidate) => candidate.textContent?.trim() === label);

    if (found === undefined) {
      throw new Error(`no button ${label}`);
    }

    return found;
  }

  async function paste(text: string): Promise<void> {

    const area = dialogElement().querySelector('textarea') as HTMLTextAreaElement;

    area.value = text;
    area.dispatchEvent(new Event('input'));
    area.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(backend.previewPatch).toHaveBeenCalled());
  }

  it('toont eerst wat er verandert en past pas toe na Apply', async () => {
    backend.previewPatch.mockResolvedValue(preview());
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());

    await vi.waitFor(() => expect(button('Apply').disabled).toBe(true));
    await paste(PATCH);

    expect(backend.previewPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: PATCH, file: '' }, false);
    await vi.waitFor(() => expect(dialogElement().textContent).toContain('1 file change: +1 −0'));
    expect(backend.applyPatch).not.toHaveBeenCalled();

    button('Apply').click();
    await done;

    expect(backend.applyPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: PATCH, file: '' }, { threeWay: false, commit: false });
    expect(document.querySelector('.cdk-dialog-container')).toBeNull();
  });

  it('neemt een patchbestand uit de open-dialoog en stuurt het pad mee', async () => {
    backend.chooseOpenFile.mockResolvedValue('/home/jan/fix.patch');
    backend.previewPatch.mockResolvedValue(preview());
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());

    button('Choose file…').click();
    await vi.waitFor(() => expect(backend.previewPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: '', file: '/home/jan/fix.patch' }, false));
    await vi.waitFor(() => expect(button('Apply').disabled).toBe(false));
    expect(dialogElement().textContent).toContain('/home/jan/fix.patch');

    button('Apply').click();
    await done;

    expect(backend.applyPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: '', file: '/home/jan/fix.patch' }, { threeWay: false, commit: false });
  });

  it('weigert een patch die niet past en biedt een driewegsamenvoeging aan', async () => {
    backend.previewPatch.mockResolvedValueOnce(preview({ applies: false, canThreeWay: true, problem: 'error: patch failed: a.txt:1' }));
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());
    await paste(PATCH);

    await vi.waitFor(() => expect(dialogElement().textContent).toContain('This patch does not apply.'));
    expect(dialogElement().textContent).toContain('error: patch failed: a.txt:1');
    expect(button('Apply').disabled).toBe(true);

    backend.previewPatch.mockResolvedValueOnce(preview());
    (dialogElement().querySelector('input[type="checkbox"]') as HTMLInputElement).click();
    await vi.waitFor(() => expect(backend.previewPatch).toHaveBeenLastCalledWith(REPOSITORY.root, { text: PATCH, file: '' }, true));
    await vi.waitFor(() => expect(button('Apply').disabled).toBe(false));

    button('Apply').click();
    await done;

    expect(backend.applyPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: PATCH, file: '' }, { threeWay: true, commit: false });
  });

  it('biedt een commit aan voor een patch met een mailkop', async () => {
    backend.previewPatch.mockResolvedValue(preview({ mailbox: true, subject: 'Voeg twee toe', author: 'Anna <anna@example.com>' }));
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());
    await paste('From abc\n' + PATCH);

    await vi.waitFor(() => expect(dialogElement().textContent).toContain('Apply as a commit by Anna'));
    (dialogElement().querySelector('input[type="checkbox"]') as HTMLInputElement).click();
    button('Apply').click();
    await done;

    expect(backend.applyPatch).toHaveBeenCalledWith(REPOSITORY.root, expect.anything(), { threeWay: false, commit: true });
  });

  it('doet niets bij annuleren', async () => {
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());

    button('Cancel').click();
    await done;

    expect(backend.applyPatch).not.toHaveBeenCalled();
  });

  it('zegt waar de conflicten staan na een driewegsamenvoeging', async () => {
    backend.previewPatch.mockResolvedValue(preview());
    backend.applyPatch.mockResolvedValue({ files: [], committed: false, conflicts: ['a.txt'] });
    const refresh = vi.spyOn(TestBed.inject(ChangesStore), 'refresh');
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());
    await paste(PATCH);
    await vi.waitFor(() => expect(button('Apply').disabled).toBe(false));
    button('Apply').click();

    await vi.waitFor(() => expect(dialogElement().textContent).toContain('Applied with conflicts'));
    expect(dialogElement().textContent).toContain('a.txt');
    expect(refresh).toHaveBeenCalled();
    button('OK').click();
    await done;
  });

  it('zegt wat git meldde als het toepassen mislukt', async () => {
    backend.previewPatch.mockResolvedValue(preview());
    backend.applyPatch.mockRejectedValue(new AppError('patch_does_not_apply', 'error: a.txt: does not match index'));
    const done = actions.apply();
    await vi.waitFor(() => expect(dialogElement()).not.toBeNull());
    await paste(PATCH);
    await vi.waitFor(() => expect(button('Apply').disabled).toBe(false));
    button('Apply').click();

    await vi.waitFor(() => expect(dialogElement().textContent).toContain('Could not apply the patch'));
    expect(dialogElement().textContent).toContain('does not match index');
    button('OK').click();
    await done;
  });
});
