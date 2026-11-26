import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { sparseTree } from '../../testing/fake-health';
import { chooseSparseFolders } from './sparse-dialog';

const ROOT = 'C:\\code\\repo';

describe('SparseDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Geeft de boom die het dialoog laadt. */
  function tree(overrides: Parameters<typeof sparseTree>[0] = {}): void {

    backend.sparseTree.mockReturnValue({ result: Promise.resolve(sparseTree(overrides)), cancel: () => undefined });
  }

  async function open(): Promise<{ closed: Promise<boolean> }> {

    const closed = chooseSparseFolders(TestBed.inject(Dialog), { root: ROOT, name: 'repo' });

    await vi.waitFor(() => expect(dialog()?.querySelector('.sparse__tree')).not.toBeNull());
    await settle();

    return { closed };
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.sparse');
  }

  function row(path: string): HTMLElement {

    return dialog()?.querySelector(`[data-path="${path}"]`) as HTMLElement;
  }

  function checkbox(path: string): HTMLInputElement {

    return row(path).querySelector('input[type="checkbox"]') as HTMLInputElement;
  }

  function apply(): HTMLButtonElement {

    return dialog()?.querySelector('.button--primary') as HTMLButtonElement;
  }

  async function click(label: string): Promise<void> {

    const target = [...(dialog()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent?.trim() === label);

    expect(target, `knop ${label}`).toBeDefined();
    target?.click();
    await settle();
  }

  async function expand(path: string): Promise<void> {

    (row(path).querySelector('.row__toggle') as HTMLButtonElement).click();
    await settle();
  }

  it('lists the folders of the repository, with the children of a folder behind its arrow', async () => {
    await open();

    expect(dialog()?.querySelectorAll('[role="treeitem"]')).toHaveLength(2);
    expect(row('src')).not.toBeNull();
    expect(row('src/app')).toBeNull();

    await expand('src');

    expect(row('src/app')).not.toBeNull();
    expect(row('src/lib')).not.toBeNull();
  });

  it('sets the folders you checked, without what a parent already has', async () => {
    const { closed } = await open();

    await expand('src');
    checkbox('src/app').click();
    checkbox('docs').click();
    checkbox('src').click();
    await settle();

    // src is gekozen: wat eronder staat doet mee en kan niet los uit.
    expect(checkbox('src/app').checked).toBe(true);
    expect(checkbox('src/app').disabled).toBe(true);

    await click('Apply');

    expect(backend.setSparse).toHaveBeenCalledWith(ROOT, ['docs', 'src']);
    expect(await closed).toBe(true);
  });

  it('shows what is chosen now, and cannot apply an unchanged choice', async () => {
    tree({ enabled: true, cone: true, selected: ['src/app'] });
    await open();

    expect(checkbox('src/app').checked).toBe(true);
    expect(checkbox('src').indeterminate).toBe(true);
    expect(apply().disabled).toBe(true);

    checkbox('docs').click();
    await settle();

    expect(apply().disabled).toBe(false);
  });

  it('turns sparse checkout off', async () => {
    tree({ enabled: true, cone: true, selected: ['docs'] });
    const { closed } = await open();

    await click('Turn off sparse checkout');

    expect(backend.disableSparse).toHaveBeenCalledWith(ROOT);
    expect(await closed).toBe(true);
  });

  it('shows waiting, not an error, while a partial clone fetches files', async () => {
    tree({ partial: true });

    let finish: () => void = () => undefined;

    backend.setSparse.mockReturnValue({ result: new Promise<void>((resolve) => (finish = resolve)), cancel: () => finish() });
    const { closed } = await open();

    checkbox('docs').click();
    await settle();
    await click('Apply');

    expect(dialog()?.textContent).toContain('It is waiting, not failing.');
    expect(dialog()?.querySelector('[role="alert"]')).toBeNull();

    finish();

    expect(await closed).toBe(true);
  });

  it('keeps the dialog and shows the error when git refuses', async () => {
    // De afwijzing ontstaat pas bij het aanroepen: een afwijzing die al klaarstaat, telt als onopgevangen.
    backend.setSparse.mockImplementation(() => ({
      result: Promise.reject(new AppError('git_failed', 'error: the following paths have modifications')),
      cancel: () => undefined,
    }));
    await open();

    checkbox('docs').click();
    await settle();
    await click('Apply');

    await vi.waitFor(() => expect(dialog()?.querySelector('[role="alert"]')?.textContent).toContain('the following paths have modifications'));
  });
});
