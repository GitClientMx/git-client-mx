import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { askSpec } from './spec-dialog';
import { specCriteria, specProblem } from './spec-text';

describe('spec first', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => TestBed.inject(Dialog).closeAll());

  function button(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('app-spec-dialog button')].find((item) => item.textContent?.trim() === label);
  }

  function type(selector: string, text: string): void {

    const field = document.querySelector<HTMLInputElement>(selector) as HTMLInputElement;

    field.value = text;
    field.dispatchEvent(new Event('input'));
  }

  it('leest de criteria en zegt wat er mis is', () => {
    expect(specCriteria('# Spec: A\n## Acceptance criteria\n- [ ] one\n2. two\n## Out of scope\n- no')).toEqual(['one', 'two']);
    expect(specProblem('Just a task')).toContain('# Spec:');
    expect(specProblem('# Spec: A')).toContain('Acceptance criteria');
  });

  it('schrijft een spec, herziet met een opmerking bij een regel en geeft hem terug', async () => {
    const result = askSpec(TestBed.inject(Dialog), { root: REPOSITORY.root, description: 'Add dark mode', text: '' });

    await vi.waitFor(() => expect(button('Write spec')?.disabled).toBe(false));
    button('Write spec')?.click();
    await vi.waitFor(() => expect(button('Use this spec')?.disabled).toBe(false));
    expect(backend.sendSpec).toHaveBeenCalledWith(REPOSITORY.root, 'p4', []);
    expect(button('Revise with Claude')?.disabled).toBe(true);

    button('Comment')?.click();
    await vi.waitFor(() => expect(document.querySelector('[aria-label="Comment on line 1"]')).not.toBeNull());
    document.querySelector<HTMLButtonElement>('[aria-label="Comment on line 1"]')?.click();
    await vi.waitFor(() => expect(document.querySelector('[aria-label="Comment for line 1"]')).not.toBeNull());
    type('[aria-label="Comment for line 1"]', 'Shorter title');
    await vi.waitFor(() => expect(button('Revise with Claude')?.disabled).toBe(false));
    button('Revise with Claude')?.click();
    await vi.waitFor(() => expect(backend.previewSpec).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ comments: [{ line: 1, comment: 'Shorter title' }] })));

    await vi.waitFor(() => expect(button('Use this spec')?.disabled).toBe(false));
    button('Use this spec')?.click();
    await expect(result).resolves.toContain('# Spec: Dark mode');
  });
});
