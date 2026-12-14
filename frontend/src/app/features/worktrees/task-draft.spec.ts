import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { AskFirstStore } from '../../core/state/ask-first-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { DossierStart } from '../dossiers/dossier-start';
import { MAX_TASK } from './agent-rules';
import { ASK_FIRST, askFirstTask, canAskFirst } from './ask-first';

describe('Opdracht uitwerken en eerst vragen stellen', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.removeItem('agent-ask-first');
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  let fixture: ComponentFixture<DossierStart>;

  async function render(): Promise<HTMLElement> {

    fixture = TestBed.createComponent(DossierStart);
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((item) => item.textContent?.trim() === label);
  }

  function field(root: ParentNode): HTMLTextAreaElement {

    return root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement;
  }

  function type(root: ParentNode, text: string): void {

    field(root).value = text;
    field(root).dispatchEvent(new Event('input'));
  }

  function checkbox(root: ParentNode): HTMLInputElement {

    return root.querySelector<HTMLInputElement>('.compose__ask input') as HTMLInputElement;
  }

  it('vraagt niets zonder opdracht, zonder start of als de alinea er niet bij past', () => {
    const room = MAX_TASK - askFirstTask('', true).length;

    expect(canAskFirst('a '.repeat(room / 2), 'app')).toBe(true);
    expect(canAskFirst(`${'a'.repeat(room)} b`, 'app')).toBe(false);
    expect(canAskFirst('  ', 'app')).toBe(false);
    expect(canAskFirst('Fix it', 'none')).toBe(false);
    expect(canAskFirst('Fix it', 'terminal')).toBe(true);
    expect(askFirstTask('Fix it', false)).toBe('Fix it');
  });

  it('staat standaard aan, en onthoudt dat je hem uitzette voor de volgende agent en na een herstart', async () => {
    const root = await render();

    expect(checkbox(root).checked).toBe(true);
    expect(checkbox(root).disabled).toBe(true);
    type(root, 'Fix the parser');
    await vi.waitFor(() => expect(checkbox(root).disabled).toBe(false));
    checkbox(root).click();
    // Een gebruiker klikt pas op Start als het vinkje getekend is.
    await fixture.whenStable();
    await vi.waitFor(() => expect(button(root, 'Start agent')?.disabled).toBe(false));
    button(root, 'Start agent')?.click();

    await vi.waitFor(() => expect(field(root).value).toBe(''));
    expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ task: 'Fix the parser' }));
    await fixture.whenStable();
    expect(checkbox(root).checked).toBe(false);
    // Een nieuwe store leest wat bewaard is, zoals na een herstart van de app.
    expect(TestBed.runInInjectionContext(() => new AskFirstStore()).enabled()).toBe(false);
  });

  it('neemt de alinea mee de taakrij in', async () => {
    backend.addTask.mockResolvedValue({ id: 't1', title: 'task', task: 'Fix the parser', attempts: 1, created: new Date(), startAt: '', error: '' });

    const root = await render();

    type(root, 'Fix the parser');
    await vi.waitFor(() => expect(button(root, 'Queue for later')?.disabled).toBe(false));
    button(root, 'Queue for later')?.click();

    await vi.waitFor(() => expect(backend.addTask).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ task: `Fix the parser\n\n${ASK_FIRST}` })));
  });

  it('werkt de tekst uit in het veld en zet hem met Undo terug', async () => {
    const root = await render();

    expect(button(root, 'Work out with Claude')?.disabled).toBe(true);
    type(root, 'the parser is broken or something');
    await vi.waitFor(() => expect(button(root, 'Work out with Claude')?.disabled).toBe(false));
    button(root, 'Work out with Claude')?.click();

    await vi.waitFor(() => expect(field(root).value).toBe('**Goal**\nFix the parser'));
    expect(backend.previewBrief).toHaveBeenCalledWith(REPOSITORY.root, 'the parser is broken or something');
    expect(backend.createAgents).not.toHaveBeenCalled();

    await vi.waitFor(() => expect(button(root, 'Undo')).toBeDefined());
    button(root, 'Undo')?.click();
    await vi.waitFor(() => expect(field(root).value).toBe('the parser is broken or something'));
    expect(button(root, 'Undo')).toBeUndefined();
  });

  it('biedt geen Undo meer als je daarna zelf typt, en laat een spec met rust', async () => {
    const root = await render();

    type(root, 'the parser is broken');
    await vi.waitFor(() => expect(button(root, 'Work out with Claude')?.disabled).toBe(false));
    button(root, 'Work out with Claude')?.click();
    await vi.waitFor(() => expect(button(root, 'Undo')).toBeDefined());

    type(root, 'My own words now');
    await vi.waitFor(() => expect(button(root, 'Undo')).toBeUndefined());

    type(root, '# Spec: Dark mode\n\n## Acceptance criteria\n- A switch');
    await vi.waitFor(() => expect(button(root, 'Work out with Claude')?.disabled).toBe(true));
  });

  it('houdt je tekst als Claude niets bruikbaars geeft', async () => {
    backend.previewBrief.mockRejectedValue(new AppError('assistant_invalid_brief', ''));

    const root = await render();

    type(root, 'the parser is broken');
    await vi.waitFor(() => expect(button(root, 'Work out with Claude')?.disabled).toBe(false));
    button(root, 'Work out with Claude')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('your text is kept'));
    expect(field(root).value).toBe('the parser is broken');
  });
});
