import { ComponentFixture, TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, noteSuggestion, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { NoteSuggestions } from './note-suggestions';

describe('NoteSuggestions', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<NoteSuggestions>;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    fixture = TestBed.createComponent(NoteSuggestions);
    await settle();

    return fixture.nativeElement as HTMLElement;
  }

  async function settle(): Promise<void> {

    await fixture.whenStable();
    fixture.detectChanges();
  }

  function buttons(element: HTMLElement, label: string): HTMLButtonElement[] {

    return Array.from(element.querySelectorAll('button')).filter((candidate) => candidate.textContent?.trim() === label);
  }

  it('tekent niets zonder voorstellen', async () => {
    const element = await render();

    expect(element.textContent?.trim()).toBe('');
  });

  it('toont wat er voorgesteld is en wat het vervangt', async () => {
    backend.noteSuggestions.mockResolvedValue([noteSuggestion({ replaces: 'Old advice.' })]);

    const element = await render();

    expect(element.textContent).toContain('1 note suggested by agents');
    expect(element.textContent).toContain('Run task build first.');
    expect(element.textContent).toContain('Old advice.');
    expect(buttons(element, 'Approve all')).toHaveLength(0);
  });

  it('keurt in één keer goed wat er op het scherm staat', async () => {
    backend.noteSuggestions.mockResolvedValueOnce([noteSuggestion(), noteSuggestion({ id: 's2', topic: 'Lint' })]).mockResolvedValue([]);

    const element = await render();
    const approved = vi.fn();

    fixture.componentInstance.approved.subscribe(approved);
    expect(element.textContent).toContain('2 notes suggested by agents');
    buttons(element, 'Approve all')[0].click();

    await vi.waitFor(() => expect(backend.approveNoteSuggestions).toHaveBeenCalledWith(REPOSITORY.root, ['s1', 's2']));
    await settle();
    expect(approved).toHaveBeenCalledOnce();
    expect(element.textContent?.trim()).toBe('');
  });

  it('wijst één voorstel af', async () => {
    backend.noteSuggestions.mockResolvedValue([noteSuggestion()]);

    const element = await render();

    buttons(element, 'Dismiss')[0].click();

    await vi.waitFor(() => expect(backend.dismissNoteSuggestions).toHaveBeenCalledWith(REPOSITORY.root, ['s1']));
  });

  it('leest opnieuw als er een voorstel bij komt, alleen voor de open repository', async () => {
    const element = await render();

    backend.noteSuggestions.mockResolvedValue([noteSuggestion()]);
    backend.emitNoteSuggested('C:\\elders');
    await settle();
    expect(element.textContent?.trim()).toBe('');

    backend.emitNoteSuggested(REPOSITORY.root);

    await vi.waitFor(async () => {
      await settle();
      expect(element.textContent).toContain('1 note suggested by agents');
    });
  });
});
