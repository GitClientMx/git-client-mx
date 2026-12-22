import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { PointedElement, PointedElements, PromptState } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, terminal } from '../../testing/fake-backend';
import { PointAt } from './point-at';

describe('PointAt', () => {
  let backend: FakeBackend;

  const agent = agentWorktree('one');
  const element: PointedElement = {
    id: 'e1', selector: 'app-cart > button.checkout', tag: 'button', text: 'Pay now', label: '', components: ['app-cart', 'app-root'],
    page: '/cart', sources: [{ path: 'src/cart.component.ts', why: 'uses <app-cart>, text "Pay now"' }], image: 'data:image/png;base64,cG5n',
    created: new Date(0),
  };
  const ready: PointedElements = { can: true, why: '', pointing: false, problem: '', elements: [] };

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(PointAt);

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(backend.pointedElements).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: HTMLElement, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
  }

  it('leest niet opnieuw bij een nieuw object of een andere prompt, wel als een startcommando begint', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(PointAt);
    const terminals = TestBed.inject(TerminalStore);

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(backend.pointedElements).toHaveBeenCalled());
    await fixture.whenStable();
    backend.pointedElements.mockClear();

    terminals.add(terminal({ id: 'claude', path: agent.path }));
    backend.emitTerminalPrompt({ id: 'claude', prompt: PromptState.PromptWorking });
    fixture.componentRef.setInput('worktree', { ...agent, head: 'f'.repeat(40) });
    await fixture.whenStable();

    expect(backend.pointedElements).not.toHaveBeenCalled();

    terminals.add(terminal({ id: 'dev', path: agent.path, command: 'npm run dev' }));
    await vi.waitFor(() => expect(backend.pointedElements).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
  });

  it('blijft weg zolang er niets aan te wijzen is', async () => {
    backend.pointedElements.mockResolvedValue({ ...ready, can: false, why: 'start the app with Try this branch first' });
    const root = await render();

    expect(root.querySelector('.point')).toBeNull();
  });

  it('zet de aanwijsmodus aan en toont dat de app op een klik wacht', async () => {
    backend.pointedElements.mockResolvedValue(ready);
    const root = await render();

    backend.pointedElements.mockResolvedValue({ ...ready, pointing: true });
    button(root, 'Point at an element')?.click();

    await vi.waitFor(() => expect(backend.pointAt).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
    await vi.waitFor(() => expect(root.textContent).toContain('Hover in the app window and click an element.'));

    button(root, 'Stop')?.click();
    await vi.waitFor(() => expect(backend.stopPointing).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
  });

  it('toont het aangewezen element na het event, met uitsnede en bronbestanden', async () => {
    backend.pointedElements.mockResolvedValue({ ...ready, pointing: true });
    const root = await render();

    backend.pointedElements.mockResolvedValue({ ...ready, elements: [element] });
    backend.emitPointedElement('/elders');
    backend.emitPointedElement(agent.path);

    await vi.waitFor(() => expect(root.querySelector('.point__item')).not.toBeNull());
    expect(root.querySelector('img')?.getAttribute('src')).toBe(element.image);
    expect(root.textContent).toContain('app-cart > button.checkout');
    expect(root.textContent).toContain('“Pay now”');
    expect(root.textContent).toContain('inside app-cart < app-root');
    expect(root.textContent).toContain('src/cart.component.ts');
  });

  it('stuurt pas met een vraag, en dan met die vraag', async () => {
    backend.pointedElements.mockResolvedValue({ ...ready, elements: [element] });
    const root = await render();
    await vi.waitFor(() => expect(root.querySelector('textarea')).not.toBeNull());

    expect(button(root, 'Send to agent')?.disabled).toBe(true);

    const request = root.querySelector('textarea') as HTMLTextAreaElement;

    request.value = 'Make it red';
    request.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(root, 'Send to agent')?.disabled).toBe(false));
    button(root, 'Send to agent')?.click();

    await vi.waitFor(() => expect(backend.sendPointed).toHaveBeenCalledWith(REPOSITORY.root, agent.path, 'e1', 'Make it red'));
  });

  it('haalt een element weg en zegt waarom het aanwijzen stopte', async () => {
    backend.pointedElements.mockResolvedValue({ ...ready, problem: 'no window on the debug port', elements: [element] });
    const root = await render();
    await vi.waitFor(() => expect(root.textContent).toContain('Pointing stopped: no window on the debug port'));

    button(root, 'Remove')?.click();

    await vi.waitFor(() => expect(backend.forgetPointed).toHaveBeenCalledWith(REPOSITORY.root, agent.path, 'e1'));
  });
});
