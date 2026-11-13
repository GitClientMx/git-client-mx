import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { App } from './app';
import { routes } from './app.routes';
import { AppError } from './core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend } from './testing/fake-backend';

describe('App', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter(routes), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(App);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(root.querySelectorAll('button')).find((candidate) => candidate.textContent?.trim().startsWith(label));

    if (found === undefined) {
      throw new Error(`geen knop "${label}"`);
    }

    return found;
  }

  it('toont de git-versie en nog geen repository', async () => {
    const root = await render();

    expect(root.querySelector('.statusbar')?.textContent).toContain('git 2.54.0.windows.1');
    expect(root.querySelector('.sidebar__name')?.textContent).toContain('Geen repository');
    expect(button(root, 'Openen').disabled).toBe(false);
  });

  it('schakelt de weergaven pas in als er een repository open is', async () => {
    const root = await render();

    expect(root.querySelectorAll('.sidebar__nav a')).toHaveLength(0);
    expect(root.querySelectorAll('.sidebar__link--disabled')).toHaveLength(3);
  });

  it('kan niet openen zonder git', async () => {
    backend.gitInfo.mockRejectedValue(new AppError('git_not_found', ''));

    const root = await render();

    expect(root.querySelector('.statusbar')?.textContent).toContain('git niet gevonden');
    expect(button(root, 'Openen').disabled).toBe(true);
  });
});
