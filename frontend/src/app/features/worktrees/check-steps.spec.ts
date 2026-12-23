import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AgentState } from '../../core/wails/backend';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { errorToasts, lastSuccessText } from '../../testing/toasts';
import { CheckSteps } from './check-steps';

describe('CheckSteps', () => {
  it('stuurt alleen de afgekeurde stappen terug, met de opmerking', async () => {
    const backend = createFakeBackend();

    backend.sendChecks.mockResolvedValue({ prompt: 'p', terminal: '', sent: true });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(CheckSteps);
    const status = { state: AgentState.AgentDone, message: '', options: [], plan: [], step: 0, checks: ['Open Settings', 'Click Save'], at: new Date() };

    fixture.componentRef.setInput('worktree', { path: 'C:\\w', status });
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;
    const click = (label: string): void => root.querySelector<HTMLButtonElement>(`[aria-label="${label}"]`)?.click();

    click('Works: Open Settings');
    click('Fails: Click Save');
    await fixture.whenStable();

    const [note] = root.querySelectorAll('input');

    note.value = 'niets gebeurt';
    note.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    [...root.querySelectorAll('button')].find((button) => button.textContent?.includes('Send back'))?.click();

    await vi.waitFor(() => expect(backend.sendChecks).toHaveBeenCalledWith(REPOSITORY.root, 'C:\\w', [{ step: 'Click Save', note: 'niets gebeurt' }]));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Sent 1 step to Claude Code.'));
    expect(errorToasts()).toEqual([]);
  });
});
