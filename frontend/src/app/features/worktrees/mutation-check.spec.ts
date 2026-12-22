import { TestBed } from '@angular/core/testing';

import { MutationRun } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { MutationCheckSection } from './mutation-check';

const PATH = '/w/one';

function state(patch: Partial<MutationRun> = {}): MutationRun {

  return {
    phase: 'done',
    running: false,
    safetyNet: false,
    noReport: false,
    worktree: PATH,
    branch: 'agent/one',
    max: 10,
    candidates: 2,
    skipped: 0,
    planned: 2,
    results: [
      { file: 'pkg/p.go', line: 3, original: '<', replacement: '>=', snippet: 'func Small(n int) bool { return n < 3 }', outcome: 'killed', durationMs: 5, detail: '--- FAIL: TestSmall' },
      { file: 'pkg/p.go', line: 7, original: '==', replacement: '!=', snippet: 'func Eq(a, b int) bool { return a == b }', outcome: 'survived', durationMs: 5, detail: '' },
    ],
    killed: 1,
    survived: 1,
    notCompiling: 0,
    timedOut: 0,
    untested: 0,
    failing: 0,
    testFiles: 1,
    otherFiles: 0,
    problem: '',
    durationMs: 10,
    ...patch,
  };
}

describe('MutationCheckSection', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(MutationCheckSection);

    fixture.componentRef.setInput('root', REPOSITORY.root);
    fixture.componentRef.setInput('path', PATH);
    await fixture.whenStable();
    await vi.waitFor(() => expect(backend.mutationStatus).toHaveBeenCalled());
    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  function button(element: HTMLElement, label: string): HTMLButtonElement | undefined {

    return Array.from(element.querySelectorAll('button')).find((b) => b.textContent?.includes(label));
  }

  it('noemt de talen en zegt dat een overlevende geen bewijs is', async () => {
    const element = await render();

    expect(element.textContent).toContain('run the whole test command of the merge queue');
    expect(element.textContent).toContain('equivalent mutants');
    expect(backend.startMutationCheck).not.toHaveBeenCalled();
  });

  it('start op verzoek met het ingestelde maximum', async () => {
    const element = await render();
    const input = element.querySelector<HTMLInputElement>('.mutation__limit') as HTMLInputElement;

    input.value = '5';
    input.dispatchEvent(new Event('change'));
    button(element, 'Run the check')?.click();

    await vi.waitFor(() => expect(backend.startMutationCheck).toHaveBeenCalledWith(REPOSITORY.root, PATH, 5));
  });

  it('meldt "N van M" met bestand en regel, en telt een mutatie die niet compileert niet mee', async () => {
    const run = state({
      notCompiling: 1,
      results: [...state().results, { file: 'pkg/q.go', line: 1, original: '<', replacement: '>=', snippet: '', outcome: 'not-compiling', durationMs: 1, detail: '' }],
    });
    backend.mutationStatus.mockResolvedValue(run);
    const element = await render();

    expect(element.textContent).toContain('1 of 2 mutations survived');
    expect(element.textContent).toContain('pkg/p.go:7  == becomes !=');
    expect(element.textContent).toContain('1 mutation did not compile and are not counted.');
    expect(element.querySelectorAll('.mutation__result--survived').length).toBe(1);
  });

  it('stuurt de overlevende mutaties op verzoek naar de agent', async () => {
    backend.mutationStatus.mockResolvedValue(state());
    const element = await render();

    button(element, 'Ask the agent to catch these')?.click();

    await vi.waitFor(() => expect(backend.sendMutations).toHaveBeenCalledWith(REPOSITORY.root, PATH));
  });

  it('heeft niets te sturen zonder overlevende mutaties', async () => {
    backend.mutationStatus.mockResolvedValue(state({ survived: 0, killed: 2 }));
    const element = await render();

    expect(button(element, 'Ask the agent to catch these')).toBeUndefined();
  });

  it('toont niets van een run van een andere branch', async () => {
    backend.mutationStatus.mockResolvedValue(state({ worktree: '/w/other' }));
    const element = await render();

    expect(element.querySelectorAll('.mutation__result').length).toBe(0);
    expect(element.textContent).not.toContain('of 2 mutations');
  });

  it('volgt een run aan de hand van de meldingen van de backend', async () => {
    backend.mutationStatus.mockResolvedValue(state({ running: true, phase: 'running', planned: 3 }));
    const element = await render();

    backend.mutationStatus.mockResolvedValue(state());
    backend.emitMutationCheck(REPOSITORY.root);

    await vi.waitFor(() => expect(element.textContent).toContain('1 of 2 mutations survived'));
  });

  it('laat tijdens een run de knop Stop zien en breekt af', async () => {
    backend.mutationStatus.mockResolvedValue(state({ running: true, phase: 'running', planned: 3 }));
    const element = await render();

    expect(element.textContent).toContain('Trying 3 of 3');
    button(element, 'Stop')?.click();

    await vi.waitFor(() => expect(backend.cancelMutationCheck).toHaveBeenCalledWith(REPOSITORY.root));
  });
});
