import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { agentNote, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { AgentNotes } from './agent-notes';

describe('AgentNotes', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const repositories = TestBed.inject(RepositoryStore);

    await repositories.open(REPOSITORY.root);

    const fixture = TestBed.createComponent(AgentNotes);

    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  function button(element: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(element.querySelectorAll('button')).find((candidate) => candidate.textContent?.trim() === label);

    return found as HTMLButtonElement;
  }

  it('toont de notities met agent en datum', async () => {
    backend.agentNotes.mockResolvedValue([agentNote()]);

    const element = await render();

    expect(element.textContent).toContain('Integration tests');
    expect(element.textContent).toContain('Start the db with make db-up first.');
    expect(element.textContent).toContain('Claude Code, 2026-11-21');
  });

  it('noemt de gebruiker als schrijver van een eigen notitie', async () => {
    backend.agentNotes.mockResolvedValue([agentNote({ agent: '', byUser: true })]);

    const element = await render();

    expect(element.textContent).toContain('you, 2026-11-21');
    expect(element.textContent).not.toContain('unknown agent');
  });

  it('zegt dat er nog geen notities zijn', async () => {
    const element = await render();

    expect(element.textContent).toContain('No notes yet');
  });

  it('bewerkt een notitie', async () => {
    backend.agentNotes.mockResolvedValue([agentNote()]);

    const element = await render();

    button(element, 'Edit').click();
    TestBed.tick();

    const text = element.querySelector<HTMLTextAreaElement>('textarea')!;

    text.value = 'Use docker compose.';
    text.dispatchEvent(new Event('input'));
    TestBed.tick();
    button(element, 'Save').click();

    await vi.waitFor(() => expect(backend.updateAgentNote).toHaveBeenCalledWith(REPOSITORY.root, 'n1', 'Integration tests', 'Use docker compose.'));
  });

  it('wist een notitie met één klik en laadt de lijst opnieuw', async () => {
    backend.agentNotes.mockResolvedValueOnce([agentNote()]).mockResolvedValue([]);

    const element = await render();

    button(element, 'Delete').click();

    await vi.waitFor(() => expect(backend.deleteAgentNote).toHaveBeenCalledWith(REPOSITORY.root, 'n1'));
    await vi.waitFor(() => {
      TestBed.tick();

      expect(element.textContent).toContain('No notes yet');
    });
  });

  it('meldt een fout van de backend', async () => {
    backend.agentNotes.mockResolvedValue([agentNote()]);
    backend.deleteAgentNote.mockRejectedValue(new AppError('internal', 'disk full'));

    const element = await render();

    button(element, 'Delete').click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('disk full'));
  });

  it('voegt een notitie van de gebruiker toe en laadt de lijst opnieuw', async () => {
    backend.agentNotes.mockResolvedValueOnce([]).mockResolvedValue([agentNote()]);

    const element = await render();

    button(element, 'Add note').click();
    TestBed.tick();

    const topic = element.querySelector<HTMLInputElement>('.notes__topic')!;
    const text = element.querySelector<HTMLTextAreaElement>('textarea')!;

    topic.value = 'Build';
    topic.dispatchEvent(new Event('input'));
    text.value = 'Run task build first.';
    text.dispatchEvent(new Event('input'));
    TestBed.tick();
    button(element, 'Save').click();

    await vi.waitFor(() => expect(backend.addAgentNote).toHaveBeenCalledWith(REPOSITORY.root, 'Build', 'Run task build first.'));
    await vi.waitFor(() => {
      TestBed.tick();

      expect(element.textContent).toContain('Integration tests');
      expect(element.querySelector('textarea')).toBeNull();
    });
  });

  it('laat een nieuwe notitie zonder onderwerp niet bewaren', async () => {
    const element = await render();

    button(element, 'Add note').click();
    TestBed.tick();

    expect(button(element, 'Save').disabled).toBe(true);
  });

  it('leest het CLAUDE.md in en laadt de lijst opnieuw', async () => {
    backend.agentNotes.mockResolvedValueOnce([]).mockResolvedValue([agentNote()]);

    const element = await render();

    button(element, 'Import CLAUDE.md').click();

    await vi.waitFor(() => expect(backend.importClaudeMd).toHaveBeenCalledWith(REPOSITORY.root));
    await vi.waitFor(() => {
      TestBed.tick();

      expect(element.textContent).toContain('Integration tests');
    });
  });

  it('meldt dat er geen CLAUDE.md is', async () => {
    backend.importClaudeMd.mockRejectedValue(new AppError('not_found', 'this repository has no CLAUDE.md in its top folder'));

    const element = await render();

    button(element, 'Import CLAUDE.md').click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('no CLAUDE.md'));
  });

  it('toont dat de onderwerpen niet aan nieuwe agents gaan, tot de gebruiker het aanzet', async () => {
    const element = await render();
    const box = element.querySelector<HTMLInputElement>('.notes__share input')!;

    expect(box.checked).toBe(false);

    backend.agentNotesShared.mockResolvedValue(true);
    box.click();

    await vi.waitFor(() => expect(backend.setAgentNotesShared).toHaveBeenCalledWith(REPOSITORY.root, true));
    await vi.waitFor(() => {
      TestBed.tick();

      expect(element.querySelector<HTMLInputElement>('.notes__share input')!.checked).toBe(true);
    });
  });

  it('laat de bewaarde keuze zien bij het openen', async () => {
    backend.agentNotesShared.mockResolvedValue(true);

    const element = await render();

    expect(element.querySelector<HTMLInputElement>('.notes__share input')!.checked).toBe(true);
  });
});
