import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { Outgoing } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { OutgoingPage } from './outgoing-page';

const A = 'a'.repeat(40);
const B = 'b'.repeat(40);
const C = 'c'.repeat(40);

const OUT: Outgoing = {
  branch: 'main',
  upstream: 'origin/main',
  remote: 'origin',
  base: '0'.repeat(40),
  behind: 0,
  commits: [
    { hash: A, parents: [B], subject: 'Derde', authorName: 'Ann', when: new Date(), added: 5, deleted: 1, files: 1, signed: false, agent: false },
    { hash: B, parents: [C], subject: 'Tweede', authorName: 'Ann', when: new Date(), added: 2, deleted: 0, files: 1, signed: false, agent: true },
    { hash: C, parents: ['0'.repeat(40)], subject: 'Eerste', authorName: 'Ann', when: new Date(), added: 1, deleted: 0, files: 1, signed: false, agent: false },
  ],
  truncated: false,
  files: [
    { path: 'src/app/a.ts', added: 6, deleted: 1, binary: false },
    { path: 'src/app/b.ts', added: 2, deleted: 0, binary: false },
  ],
  added: 8,
  deleted: 1,
  secrets: [],
  secretsPartial: false,
};

describe('OutgoingPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.outgoing.mockResolvedValue(OUT);
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: 'compare', children: [] }]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(OutgoingPage);

    fixture.autoDetectChanges();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.commit').length).toBe(3));

    return root;
  }

  function buttonWith(root: HTMLElement, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.trim() === text);
  }

  it('zegt in de kop wat er meegaat, met de commits, de mappen en de controles', async () => {
    const root = await render();

    expect(root.querySelector('.head__title')?.textContent).toContain('origin/main');
    expect(root.querySelector('.head__summary')?.textContent).toContain('3 commits · 2 files · +8 −1 · by 1 author, 1 by an agent');
    expect([...root.querySelectorAll('.commit__subject')].map((e) => e.textContent)).toEqual(['Derde', 'Tweede', 'Eerste']);
    expect(root.querySelector('.area__path')?.textContent).toBe('src/app');
    expect([...root.querySelectorAll('.check__title')].map((e) => e.textContent)).toContain('Fast-forward');

    // Een map opent zijn bestanden.
    root.querySelector<HTMLButtonElement>('.area')?.click();
    await vi.waitFor(() => expect([...root.querySelectorAll('.file__path')].map((e) => e.textContent?.trim())).toEqual(['a.ts', 'b.ts']));
  });

  it('opent een bestand in Compare, met dat bestand gekozen', async () => {
    const root = await render();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    root.querySelector<HTMLButtonElement>('.area')?.click();
    await vi.waitFor(() => expect(root.querySelectorAll('.file__path')).toHaveLength(2));
    root.querySelectorAll<HTMLButtonElement>('.file__path')[1].click();
    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: 'origin/main', b: 'main', file: 'src/app/b.ts' } }),
    );
  });

  it('pusht alles, of tot een gekozen commit', async () => {
    const root = await render();

    buttonWith(root, 'Push 3 commits')?.click();
    await vi.waitFor(() => expect(backend.push).toHaveBeenCalledWith(REPOSITORY.root));
    // Na de push laadt de pagina opnieuw wat er nog uitgaat.
    await vi.waitFor(() => expect(backend.outgoing).toHaveBeenCalledTimes(2));

    // Een klik op een commit kiest tot waar: die en alles ervoor.
    root.querySelectorAll<HTMLButtonElement>('.commit')[1].click();
    await vi.waitFor(() => expect((root.querySelector('.checks')?.textContent ?? '').replace(/\s+/g, ' ')).toContain('2 commits go now, 1 stays.'));
    expect(root.querySelector('.checks code')?.textContent).toBe('git push origin bbbbbbb:main');
    expect([...root.querySelectorAll('.commit')].map((commit) => commit.classList.contains('commit--now'))).toEqual([false, true, true]);

    buttonWith(root, 'Push 2 commits')?.click();
    await vi.waitFor(() => expect(backend.pushUpTo).toHaveBeenCalledWith(REPOSITORY.root, B));
  });

  it('kan niet pushen als de remote verder is, en zegt waarom', async () => {
    backend.outgoing.mockResolvedValue({ ...OUT, behind: 2 });
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.check--danger')?.textContent).toContain("origin/main has 2 commits you don't have"));
    expect(buttonWith(root, 'Push 3 commits')?.disabled).toBe(true);
  });

  it('opent Compare met de upstream en de branch', async () => {
    const root = await render();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    buttonWith(root, 'Open in Compare')?.click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: 'origin/main', b: 'main' } }));
  });

  it('zegt het als er niets te pushen is', async () => {
    backend.outgoing.mockResolvedValue({ ...OUT, commits: [], files: [] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(OutgoingPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.empty__title')?.textContent).toBe('Nothing to push'));
  });
});
