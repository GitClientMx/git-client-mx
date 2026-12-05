import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RebaseAction, RebasePlan, RebaseRequest } from '../../core/wails/backend';
import { rebaseCommit, rebasePlan } from '../../testing/rebase-fixture';
import { askRebase } from './rebase-editor';

describe('RebaseEditor', () => {
  const [one, two, three] = ['1', '2', '3'].map((digit) => digit.repeat(40));

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Opent de editor; de keuze zit in een object, anders wacht `await` tot de dialoog sluit. */
  async function open(plan: RebasePlan = rebasePlan()): Promise<{ request: Promise<RebaseRequest | null> }> {

    const request = askRebase(TestBed.inject(Dialog), plan);

    await vi.waitFor(() => expect(editor()).not.toBeNull());
    await settle();

    return { request };
  }

  /** Wacht tot Angular de dialoog bijwerkte: zonder zone gebeurt dat na een event pas later. */
  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function editor(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.rebase');
  }

  function subjects(): string[] {

    return [...document.querySelectorAll('.rebase__subject')].map((subject) => subject.textContent?.trim() ?? '');
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.rebase button')].find((b) => b.textContent?.trim() === label);
  }

  function summary(): string {

    return document.querySelector('.rebase__summary')?.textContent ?? '';
  }

  async function choose(row: number, action: RebaseAction): Promise<void> {

    const select = document.querySelectorAll<HTMLSelectElement>('.rebase__action')[row];

    select.value = action;
    select.dispatchEvent(new Event('change'));
    await settle();
  }

  async function type(textarea: HTMLTextAreaElement | null | undefined, text: string): Promise<void> {

    if (textarea === null || textarea === undefined) {
      throw new Error('no textarea');
    }

    textarea.value = text;
    textarea.dispatchEvent(new Event('input'));
    await settle();
  }

  async function key(row: number, name: string): Promise<void> {

    document.querySelectorAll<HTMLButtonElement>('.rebase__handle')[row].dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }));
    await settle();
  }

  it('toont de commits met de oudste boven, en start pas als er iets verandert', async () => {
    const { request } = await open();

    expect(document.querySelector('#rebase-title')?.textContent).toBe('Interactive rebase of main');
    expect(editor()?.textContent).toContain('3 commits from 1111111 to HEAD');
    expect(subjects()).toEqual(['one', 'two', 'three']);
    expect(summary()).toContain('Nothing changes yet');
    expect(button('Start rebase')?.disabled).toBe(true);
    // Zonder gepushte commits geen waarschuwing.
    expect(document.querySelector('.rebase__warning')).toBeNull();

    button('Cancel')?.click();
    expect(await request).toBeNull();
  });

  it('verandert de volgorde met de pijltjes op de greep, en zegt waar de commit staat', async () => {
    const { request } = await open();

    await key(0, 'ArrowDown');
    expect(subjects()).toEqual(['two', 'one', 'three']);
    await vi.waitFor(() => expect(document.activeElement?.getAttribute('aria-label')).toBe('Move “one”'));
    expect(document.querySelector('[aria-live="polite"]')?.textContent).toBe('“one” moved to position 2 of 3.');

    await key(2, 'Home');
    expect(subjects()).toEqual(['three', 'two', 'one']);
    // Boven de bovenste kan niet; er gebeurt niets.
    await key(0, 'ArrowUp');
    expect(subjects()).toEqual(['three', 'two', 'one']);

    expect(summary()).toContain('Change the order of the commits.');
    button('Start rebase')?.click();

    expect((await request)?.steps.map((step) => step.hash)).toEqual([three, two, one]);
  });

  it('vraagt bij reword een nieuw bericht, en geeft het mee', async () => {
    const { request } = await open();

    await choose(1, RebaseAction.RebaseReword);

    const textarea = document.querySelector<HTMLTextAreaElement>('.rebase__message textarea');

    expect(textarea?.value).toBe('two');
    await type(textarea, '');
    expect(editor()?.textContent).toContain('“two” needs a message.');
    expect(button('Start rebase')?.disabled).toBe(true);

    await type(textarea, 'twee, met een beter bericht');
    expect(summary()).toContain('Reword “two”.');
    button('Start rebase')?.click();

    expect((await request)?.steps[1]).toEqual({ hash: two, action: RebaseAction.RebaseReword, message: 'twee, met een beter bericht' });
  });

  it('stelt bij squash een bericht voor het geheel voor, en drop streept door', async () => {
    const { request } = await open();

    await choose(1, RebaseAction.RebaseSquash);

    const textarea = document.querySelector<HTMLTextAreaElement>('.rebase__message textarea');

    expect(textarea?.closest('li')?.querySelector('.rebase__subject')?.textContent).toBe('two');
    expect(textarea?.value).toBe('one\n\nbody of one\n\ntwo');
    expect(document.querySelectorAll('.rebase__item--joined').length).toBe(1);
    await type(textarea, 'een en twee');

    await choose(2, RebaseAction.RebaseDrop);
    expect(document.querySelectorAll('.rebase__item--dropped').length).toBe(1);
    expect(summary()).toContain('Combine “one” and “two” into one commit, with a new message.');
    expect(summary()).toContain('Drop “three”');
    expect(summary()).toContain('main will have 1 commit here instead of 3.');

    button('Start rebase')?.click();
    expect((await request)?.steps).toEqual([
      { hash: one, action: RebaseAction.RebasePick, message: '' },
      { hash: two, action: RebaseAction.RebaseSquash, message: 'een en twee' },
      { hash: three, action: RebaseAction.RebaseDrop, message: '' },
    ]);
  });

  it('kan de bovenste commit niet squashen', async () => {
    await open();

    await choose(0, RebaseAction.RebaseFixup);

    expect(editor()?.textContent).toContain('“one” has no commit above it to be combined with.');
    expect(button('Start rebase')?.disabled).toBe(true);
  });

  describe('met gepushte commits', () => {
    const plan = rebasePlan({
      upstream: 'origin/main',
      commits: [
        rebaseCommit({ hash: one, subject: 'one', pushed: true }),
        rebaseCommit({ hash: two, subject: 'two', pushed: true }),
        rebaseCommit({ hash: three, subject: 'three' }),
      ],
    });

    it('waarschuwt niet zolang alleen niet-gepushte commits veranderen', async () => {
      await open(plan);

      expect(document.querySelectorAll('.rebase__badge').length).toBe(2);
      await choose(2, RebaseAction.RebaseDrop);

      expect(document.querySelector('.rebase__warning')).toBeNull();
      expect(button('Start rebase')?.disabled).toBe(false);
    });

    it('waarschuwt voor geforceerd pushen, en start pas na het vinkje', async () => {
      const { request } = await open(plan);

      await choose(1, RebaseAction.RebaseReword);

      const warning = document.querySelector<HTMLElement>('.rebase__warning');

      expect(warning?.textContent).toContain('1 of these commits is already on origin/main.');
      expect(warning?.textContent).toContain('you have to force-push main');
      expect(button('Start rebase')?.disabled).toBe(true);

      warning?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
      await settle();
      expect(button('Start rebase')?.disabled).toBe(false);
      button('Start rebase')?.click();

      expect((await request)?.allowPushed).toBe(true);
    });

    it('noemt een remote als de branch geen upstream heeft', async () => {
      await open({ ...plan, upstream: '' });

      await choose(0, RebaseAction.RebaseDrop);

      expect(document.querySelector('.rebase__warning')?.textContent).toContain('2 of these commits are already on a remote.');
    });
  });

  it('verplaatst andere branches alleen mee als dat aangevinkt is', async () => {
    const commits = [
      rebaseCommit({ hash: one, subject: 'one', branches: ['onderste'] }),
      rebaseCommit({ hash: two, subject: 'two', held: ['agent/werk'] }),
      rebaseCommit({ hash: three, subject: 'three' }),
    ];
    const { request } = await open(rebasePlan({ commits }));

    expect(document.querySelector('.rebase__refs')?.textContent).toContain('Move onderste along (--update-refs)');
    expect(document.querySelector('.rebase__held')?.textContent).toContain('agent/werk');

    document.querySelector<HTMLInputElement>('.rebase__refs input')?.click();
    await choose(2, RebaseAction.RebaseDrop);
    button('Start rebase')?.click();

    expect((await request)?.moveBranches).toEqual(['onderste']);
  });

  it('laat andere branches staan zolang het niet aangevinkt is', async () => {
    const commits = [rebaseCommit({ hash: one, branches: ['onderste'] }), rebaseCommit({ hash: two, subject: 'two' })];
    const { request } = await open(rebasePlan({ commits }));

    await choose(1, RebaseAction.RebaseDrop);
    button('Start rebase')?.click();

    expect((await request)?.moveBranches).toEqual([]);
  });
});
