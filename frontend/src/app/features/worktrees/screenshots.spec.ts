import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { RouteShots } from '../../core/wails/backend';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { Pixels } from './pixel-diff';
import { PixelReader } from './pixel-reader';
import { Screenshots } from './screenshots';
import { ScreenshotsDialog } from './screenshots-dialog';
import { WorktreeActions } from './worktree-actions';

/** Een effen afbeelding. */
function pixels(width: number, height: number): Pixels {

  return { width, height, data: new Uint8ClampedArray(width * height * 4).fill(255) };
}

const taken = (image: string): RouteShots['before'] => ({ image, problem: '', output: '' });

/** Wat de dialoog krijgt: standaard één route zonder stappen. */
function dialogData(...routes: Partial<RouteShots>[]) {

  const shots = {
    routes: routes.map((route) => ({ page: '', steps: 0, before: taken('data:a'), after: taken('data:a'), ...route })),
    basePath: '',
    baseBranch: 'main',
    behind: 0,
  };

  return { shots, root: REPOSITORY.root, path: 'C:\\w', route: 0 };
}

describe('Screenshots', () => {
  async function compare(before: RouteShots['before'], after: RouteShots['before'], read: (source: string) => Promise<Pixels>) {

    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(createFakeBackend()),
        { provide: DIALOG_DATA, useValue: dialogData({ before, after }) },
        { provide: DialogRef, useValue: { close: vi.fn() } },
        { provide: PixelReader, useValue: { read } },
      ],
    });

    const fixture = TestBed.createComponent(ScreenshotsDialog);

    await fixture.whenStable();

    return { fixture, root: fixture.nativeElement as HTMLElement };
  }

  it('markeert de veranderde vlakken op beide foto\'s, per foto op eigen maat, en kan ze verbergen', async () => {
    const read = (source: string) => Promise.resolve(source === 'data:before' ? pixels(10, 10) : pixels(10, 20));
    const { fixture, root } = await compare(taken('data:before'), taken('data:after'), read);

    await vi.waitFor(() => expect(root.textContent).toContain('1 changed area, 50.0% of the pixels.'));
    await fixture.whenStable();
    expect(root.textContent).toContain('before 10×10, after 10×20');

    const areas = [...root.querySelectorAll<HTMLElement>('.shots__area')];

    // Het vlak begint onder de oude foto (die kapt het af) en halverwege de nieuwe.
    expect(areas.map((area) => area.style.top)).toEqual(['100%', '50%']);
    root.querySelector<HTMLInputElement>('.shots__mark input')?.click();
    await fixture.whenStable();
    expect(root.querySelector('.shots__area')).toBeNull();
  });

  it('zegt dat er geen verschil is bij gelijke foto\'s', async () => {
    const { root } = await compare(taken('data:a'), taken('data:a'), () => Promise.resolve(pixels(3, 3)));

    await vi.waitFor(() => expect(root.textContent).toContain('No difference: before and after are identical.'));
    expect(root.querySelector('.shots__mark')).toBeNull();
    expect(root.textContent).not.toContain('sizes differ');
  });

  it('vergelijkt niet als een foto mislukt is', async () => {
    const read = vi.fn();
    const { root } = await compare(taken('data:a'), { image: '', problem: 'nothing answered', output: '' }, read);

    expect(root.textContent).toContain('No comparison: the after screenshot failed.');
    expect(read).not.toHaveBeenCalled();
  });

  it('meldt het als de pixels niet te lezen zijn', async () => {
    const { root } = await compare(taken('data:a'), taken('data:b'), () => Promise.reject(new Error('broken')));

    await vi.waitFor(() => expect(root.textContent).toContain('The screenshots could not be compared.'));
  });

  async function render(setup: { run: string; url: string }) {

    const backend = createFakeBackend();
    const editSetup = vi.fn().mockResolvedValue(undefined);

    backend.worktreeSetup.mockResolvedValue({ files: [], command: '', ...setup });
    backend.worktreeScreenshots.mockResolvedValue({
      routes: [{ page: '/login', steps: 0, before: taken('data:image/png;base64,AA=='), after: { image: '', problem: 'nothing answered', output: 'npm: not found' } }],
      basePath: REPOSITORY.root,
      baseBranch: 'main',
      behind: 6,
    });
    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(backend),
        { provide: RepositoryStore, useValue: { repository: () => REPOSITORY } },
        { provide: WorktreeActions, useValue: { editSetup } },
      ],
    });

    const fixture = TestBed.createComponent(Screenshots);

    fixture.componentRef.setInput('worktree', { path: 'C:\\w', name: 'w' });
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    return { backend, editSetup, root, take: () => root.querySelector<HTMLButtonElement>('.button')?.click() };
  }

  it('maakt de foto\'s van de pagina die je invult en toont een mislukte kant', async () => {
    const { backend, root, take } = await render({ run: 'npm start', url: 'http://localhost:4300' });
    const page = root.querySelector('input') as HTMLInputElement;

    page.value = '/login';
    page.dispatchEvent(new Event('input'));
    take();

    await vi.waitFor(() => expect(root.textContent).toContain('After failed'));
    expect(backend.worktreeScreenshots).toHaveBeenCalledWith(REPOSITORY.root, 'C:\\w', '/login');
    expect(root.querySelector('img')?.alt).toBe('Before');
    expect(root.textContent).toContain('This branch is 6 commits behind main');
  });

  it('toont na een klik alleen die foto op ware grootte, en na nog een klik weer beide', async () => {
    const shot = { image: 'data:image/png;base64,AA==', problem: '', output: '' };

    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(createFakeBackend()),
        { provide: DIALOG_DATA, useValue: dialogData({ before: shot, after: shot }) },
        { provide: DialogRef, useValue: { close: vi.fn() } },
        { provide: PixelReader, useValue: { read: () => Promise.resolve(pixels(2, 2)) } },
      ],
    });

    const fixture = TestBed.createComponent(ScreenshotsDialog);
    const root = fixture.nativeElement as HTMLElement;
    const shown = (): string[] => [...root.querySelectorAll('img')].map((image) => image.alt);

    await fixture.whenStable();
    expect(root.textContent).not.toContain('behind');
    root.querySelectorAll<HTMLButtonElement>('.shots__zoom')[1]?.click();
    await fixture.whenStable();
    expect(shown()).toEqual(['After screenshot']);

    root.querySelector<HTMLButtonElement>('.shots__zoom')?.click();
    await fixture.whenStable();
    expect(shown()).toEqual(['Before screenshot', 'After screenshot']);
  });

  it('vraagt eerst om de instelling als er geen adres is', async () => {
    const { backend, editSetup, take } = await render({ run: 'npm start', url: '' });

    take();

    await vi.waitFor(() => expect(editSetup).toHaveBeenCalled());
    expect(backend.worktreeScreenshots).not.toHaveBeenCalled();
  });

  it('wisselt van route en stuurt een gesleept gebied met een opmerking naar de agent', async () => {
    const backend = createFakeBackend();

    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(backend),
        { provide: DIALOG_DATA, useValue: dialogData({ page: '/a' }, { page: '/login', steps: 2, after: taken('data:after') }) },
        { provide: DialogRef, useValue: { close: vi.fn() } },
        { provide: PixelReader, useValue: { read: () => Promise.resolve(pixels(100, 50)) } },
      ],
    });

    const fixture = TestBed.createComponent(ScreenshotsDialog);
    const root = fixture.nativeElement as HTMLElement;
    const click = async (selector: string, at = 0): Promise<void> => {

      root.querySelectorAll<HTMLButtonElement>(selector)[at]?.click();
      await fixture.whenStable();
    };

    await fixture.whenStable();
    await click('.shots__routes button', 1);
    expect(root.querySelector('.shots__routes')?.textContent).toContain('/login (2 steps)');
    await click('.shots__ask');

    const image = root.querySelectorAll('img')[1];
    const frame = image.parentElement as HTMLElement;
    // De foto staat op halve grootte op het scherm.
    const pointer = (type: string, clientX: number, clientY: number): void => {

      frame.dispatchEvent(new MouseEvent(type, { clientX, clientY, bubbles: true }));
    };

    Object.defineProperties(image, { naturalWidth: { value: 100 }, naturalHeight: { value: 50 } });
    image.getBoundingClientRect = () => new DOMRect(0, 0, 50, 25);
    pointer('pointerdown', 20, 10);
    pointer('pointermove', 5, 99);
    pointer('pointerup', 5, 99);
    // Een klik na het slepen vergroot de foto niet.
    await click('.shots__zoom', 1);
    expect(root.querySelectorAll('img')).toHaveLength(2);
    expect(root.textContent).toContain('About 30×30 pixels of the After picture, at 10, 20.');

    const text = root.querySelector('textarea') as HTMLTextAreaElement;

    text.value = 'Button is off';
    text.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    await click('.shots__send');

    await vi.waitFor(() => expect(backend.sendLocalReview).toHaveBeenCalled());
    expect(backend.addScreenshotComment).toHaveBeenCalledWith(REPOSITORY.root, 'C:\\w', '/login', 'after', 'data:after', { x: 10, y: 20, width: 30, height: 30 }, 'Button is off');
  });

  it('bewaart de routes met stappen naast de rest van de instelling, en zegt waar ze staan', async () => {
    const backend = createFakeBackend();
    const setup = { files: ['.env'], command: '', run: 'npm start', url: 'http://localhost:4300' };

    backend.worktreeSetup.mockResolvedValue(setup);
    backend.worktreeSetupFile.mockResolvedValue('C:\\settings.json');
    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(backend),
        { provide: RepositoryStore, useValue: { repository: () => REPOSITORY } },
        { provide: WorktreeActions, useValue: {} },
      ],
    });

    const fixture = TestBed.createComponent(Screenshots);

    fixture.componentRef.setInput('worktree', { path: 'C:\\w', name: 'w' });
    await fixture.whenStable();

    const button = (label: string): HTMLButtonElement | undefined =>
      [...document.querySelectorAll('button')].find((candidate) => candidate.textContent.trim() === label);
    const type = (selector: string, value: string): void => {

      const input = document.querySelector<HTMLInputElement>(selector) as HTMLInputElement;

      input.value = value;
      input.dispatchEvent(new Event(input.tagName === 'SELECT' ? 'change' : 'input'));
    };
    const settle = () => TestBed.inject(ApplicationRef).whenStable();

    (fixture.nativeElement as HTMLElement).querySelectorAll<HTMLButtonElement>('.button')[1]?.click();
    await vi.waitFor(() => expect(button('Add route')).toBeDefined());
    expect(document.body.textContent).toContain('plain text, not encrypted');
    expect(document.body.textContent).toContain('C:\\settings.json');
    button('Add route')?.click();
    await settle();
    button('Add step')?.click();
    await settle();
    type('app-routes-dialog select', 'fill');
    await settle();
    type('[aria-label="CSS selector"]', '#user');
    type('[aria-label="Test value"]', 'tester');
    button('Save')?.click();

    await vi.waitFor(() => expect(backend.setWorktreeSetup).toHaveBeenCalled());
    expect(backend.setWorktreeSetup).toHaveBeenCalledWith(REPOSITORY.root, { ...setup, routes: [{ page: '', steps: [{ action: 'fill', target: '#user', value: 'tester' }] }] });
    expect(backend.worktreeScreenshots).not.toHaveBeenCalled();
  });
});
