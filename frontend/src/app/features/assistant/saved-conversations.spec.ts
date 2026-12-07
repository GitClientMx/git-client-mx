import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { SavedConversations } from './saved-conversations';

describe('SavedConversations', () => {
  let backend: FakeBackend;

  const summary = { id: 'g1', repository: 'C:\\werk\\winkel', title: 'Waarom faalt de merge?', updated: new Date(0), snippet: '' };

  beforeEach(() => {
    backend = createFakeBackend();
    backend.savedConversations.mockResolvedValue([summary]);
    backend.savedConversation.mockResolvedValue({ ...summary, created: new Date(0), entries: [{ kind: 'answer', text: '<img src=x onerror=alert(1)>' }] });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('zoekt, opent als platte tekst en wist', async () => {
    const fixture = TestBed.createComponent(SavedConversations);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.item__title')?.textContent).toBe(summary.title));
    expect(root.querySelector('.item .meta')?.textContent).toContain('winkel');

    const search = root.querySelector('input') as HTMLInputElement;

    search.value = 'merge';
    search.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(backend.savedConversations).toHaveBeenLastCalledWith('merge'));

    (root.querySelector('.item__open') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(root.querySelector('.entry')?.textContent).toBe('<img src=x onerror=alert(1)>'));
    expect(root.querySelector('.entry img')).toBeNull();

    [...root.querySelectorAll('button')].find((button) => button.textContent?.trim() === 'Delete')?.click();
    await vi.waitFor(() => expect(backend.deleteSavedConversation).toHaveBeenCalledWith('g1'));
  });
});
