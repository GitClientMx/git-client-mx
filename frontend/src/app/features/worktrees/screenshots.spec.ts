import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { Shots } from '../../core/wails/backend';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { Pixels } from './pixel-diff';
import { PixelReader } from './pixel-reader';
import { Screenshots, ScreenshotsDialog } from './screenshots';
import { WorktreeActions } from './worktree-actions';

/** Een effen afbeelding. */
function pixels(width: number, height: number): Pixels {

  return { width, height, data: new Uint8ClampedArray(width * height * 4).fill(255) };
}

const taken = (image: string): Shots['before'] => ({ image, problem: '', output: '' });

describe('Screenshots', () => {
  async function compare(before: Shots['before'], after: Shots['before'], read: (source: string) => Promise<Pixels>) {

    TestBed.configureTestingModule({
      providers: [
        { provide: DIALOG_DATA, useValue: { before, after, basePath: '', baseBranch: 'main', behind: 0 } },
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
      before: { image: 'data:image/png;base64,AA==', problem: '', output: '' },
      after: { image: '', problem: 'nothing answered', output: 'npm: not found' },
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
        { provide: DIALOG_DATA, useValue: { before: shot, after: shot, basePath: '', baseBranch: 'main', behind: 0 } },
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
});
