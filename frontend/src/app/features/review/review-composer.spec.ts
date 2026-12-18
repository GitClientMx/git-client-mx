import { Component } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, localStatus, localThread, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { ReviewComments, draftLines } from './review-comments';
import { ReviewComposer } from './review-composer';

@Component({ selector: 'app-host', imports: [ReviewComposer], template: '<app-review-composer branch="agent/one" />' })
class Host {}

describe('ReviewComposer', () => {
  let backend: FakeBackend;
  let reviews: ReviewComments;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.localReviewThreads.mockResolvedValue([localThread({ replies: [{ body: 'Kept on purpose', agent: '', created: new Date('2026-11-21T10:00:00Z') }] })]);
    backend.localReviewStatuses.mockResolvedValue([localStatus()]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    reviews = TestBed.inject(ReviewComments);
  });

  afterEach(() => reviews.close());

  async function render(): Promise<{ fixture: ComponentFixture<Host>; root: HTMLElement }> {

    const fixture = TestBed.createComponent(Host);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return { fixture, root: fixture.nativeElement as HTMLElement };
  }

  function button(root: HTMLElement, text: string): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text) as HTMLButtonElement;
  }

  function type(root: HTMLElement, text: string): HTMLTextAreaElement {

    const field = root.querySelector('textarea') as HTMLTextAreaElement;

    field.value = text;
    field.dispatchEvent(new Event('input'));

    return field;
  }

  it('noemt de regels in woorden', () => {
    expect(draftLines({ side: 'new', line: 12, endLine: 0, code: '' })).toBe('line 12');
    expect(draftLines({ side: 'old', line: 3, endLine: 5, code: '' })).toBe('lines 3 to 5 (old version)');
  });

  it('toont niets zonder commentaar in wording, of bij een andere branch', async () => {
    const { root } = await render();

    expect(root.querySelector('.composer')).toBeNull();

    reviews.start('agent/other', 'a.txt', TWO_HUNKS, { old: null, new: { start: 2, end: 2 }, functionLine: '' });
    await vi.waitFor(() => expect(reviews.draft()).not.toBeNull());
    expect(root.querySelector('.composer')).toBeNull();
  });

  it('begint met de + bij de regels, met de code erbij, en bewaart de tekst', async () => {
    const { root } = await render();
    const before = reviews.saved();

    reviews.start('agent/one', 'a.txt', TWO_HUNKS, { old: null, new: { start: 2, end: 2 }, functionLine: '' });

    await vi.waitFor(() => expect(root.querySelector('.composer__title')?.textContent).toContain('a.txt, line 2'));
    expect(root.querySelector('.composer__code')?.textContent).toBe('TWEE');
    expect(button(root, 'Save comment').disabled).toBe(true);

    type(root, 'Why upper case?');
    await vi.waitFor(() => expect(button(root, 'Save comment').disabled).toBe(false));
    button(root, 'Save comment').click();

    await vi.waitFor(() => expect(backend.addLocalReviewComment).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 'a.txt', 2, 0, 'new', 'TWEE', 'Why upper case?'));
    await vi.waitFor(() => expect(root.querySelector('.composer')).toBeNull());
    expect(reviews.saved()).toBe(before + 1);
  });

  it('bewaart met Ctrl+Enter en sluit met Escape', async () => {
    const { root } = await render();

    reviews.start('agent/one', 'a.txt', TWO_HUNKS, { old: null, new: { start: 21, end: 21 }, functionLine: '' });
    await vi.waitFor(() => expect(root.querySelector('textarea')).not.toBeNull());

    type(root, 'New line?').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }));
    await vi.waitFor(() => expect(backend.addLocalReviewComment).toHaveBeenCalledTimes(1));

    reviews.start('agent/one', 'a.txt', TWO_HUNKS, { old: null, new: { start: 21, end: 21 }, functionLine: '' });
    await vi.waitFor(() => expect(root.querySelector('textarea')).not.toBeNull());
    type(root, 'Never mind').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));

    await vi.waitFor(() => expect(root.querySelector('.composer')).toBeNull());
    expect(backend.addLocalReviewComment).toHaveBeenCalledTimes(1);
  });

  it('begint ook vanuit het contextmenu', async () => {
    const { root } = await render();
    const [comment] = reviews.actions('agent/one', 'a.txt', TWO_HUNKS, { old: null, new: { start: 2, end: 2 }, functionLine: '' });

    comment.run();

    await vi.waitFor(() => expect(root.querySelector('textarea')).not.toBeNull());
  });

  it('toont een aangeklikt gesprek met de antwoorden, en markeert en verwijdert het', async () => {
    const { root } = await render();

    reviews.open('agent/one', 't1');

    await vi.waitFor(() => expect(root.querySelector('.composer__body')?.textContent).toBe('Why not return the error?'));
    expect(root.querySelector('.composer__reply')?.textContent).toContain('The agent: Kept on purpose');
    expect(root.textContent).toContain('still open');

    button(root, 'Mark addressed').click();
    await vi.waitFor(() => expect(backend.markLocalReview).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 't1', 'addressed'));

    button(root, 'Delete').click();
    await vi.waitFor(() => expect(backend.deleteLocalReviewComment).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 't1'));
    await vi.waitFor(() => expect(root.querySelector('.composer')).toBeNull());
  });
});
