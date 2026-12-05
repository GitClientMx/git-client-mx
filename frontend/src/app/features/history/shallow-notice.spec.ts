import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { DEEPEN_STEP, ShallowNotice } from './shallow-notice';

describe('ShallowNotice', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(ShallowNotice);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: HTMLElement, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('zegt niets bij een complete repository', async () => {
    const root = await render();

    expect(root.textContent?.trim()).toBe('');
  });

  it('haalt meer historie op en verdwijnt als alles er is', async () => {
    backend.shallow.mockResolvedValueOnce(true).mockResolvedValueOnce(true).mockResolvedValue(false);

    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('shallow clone'));
    button(root, `Fetch ${DEEPEN_STEP} more`)?.click();
    await vi.waitFor(() => expect(backend.deepen).toHaveBeenCalledWith(REPOSITORY.root, DEEPEN_STEP));

    await vi.waitFor(() => expect(button(root, 'Fetch all history')?.disabled).toBe(false));
    button(root, 'Fetch all history')?.click();
    await vi.waitFor(() => expect(backend.deepen).toHaveBeenLastCalledWith(REPOSITORY.root, 0));
    await vi.waitFor(() => expect(root.textContent?.trim()).toBe(''));
  });
});
