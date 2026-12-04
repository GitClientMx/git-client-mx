import { ComponentFixture, TestBed } from '@angular/core/testing';

import { TreeItem } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { BrowseTree, TREE_LIMIT } from './browse-tree';

const HASH = 'a'.repeat(40);

function item(path: string, kind: TreeItem['kind'] = 'file'): TreeItem {

  return { name: path.slice(path.lastIndexOf('/') + 1), path, kind, size: 0 };
}

describe('BrowseTree', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<BrowseTree>;
  let folders: Record<string, TreeItem[]>;
  let navigated: string[];
  let opened: string[];

  beforeEach(() => {
    folders = {
      '': [item('zz.txt'), item('src', 'directory'), item('link', 'symlink'), item('lib', 'submodule'), item('a10.txt'), item('a2.txt'), item('docs', 'directory')],
      src: [item('src/main.go'), item('src/inner', 'directory')],
      'src/inner': [item('src/inner/deep.go')],
      docs: [item('docs/gids.md')],
    };
    backend = createFakeBackend();
    backend.browseTree.mockImplementation((_root, hash, dir) => Promise.resolve({ hash, dir, entries: folders[dir] ?? [] }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  function create(current = '', file = ''): HTMLElement {

    fixture = TestBed.createComponent(BrowseTree);
    fixture.componentRef.setInput('root', 'C:\\demo');
    fixture.componentRef.setInput('rev', HASH);
    fixture.componentRef.setInput('current', current);
    fixture.componentRef.setInput('file', file);
    fixture.componentRef.setInput('label', 'demo');
    navigated = [];
    opened = [];
    fixture.componentInstance.navigate.subscribe((dir) => navigated.push(dir));
    fixture.componentInstance.openFile.subscribe((path) => opened.push(path));

    // In het document, anders krijgt niets de focus.
    const element = fixture.nativeElement as HTMLElement;

    document.body.append(element);

    return element;
  }

  afterEach(() => (fixture.nativeElement as HTMLElement).remove());

  function items(root: HTMLElement): HTMLElement[] {

    return Array.from(root.querySelectorAll<HTMLElement>('[role=treeitem]'));
  }

  function names(root: HTMLElement): string[] {

    return items(root).map((row) => row.textContent?.trim() ?? '');
  }

  function row(root: HTMLElement, name: string): HTMLElement {

    return items(root).find((candidate) => candidate.textContent?.trim() === name)!;
  }

  async function shows(root: HTMLElement, expected: string[]): Promise<void> {

    await vi.waitFor(() => expect(names(root)).toEqual(expected));
  }

  const TOP = ['demo', 'docs', 'lib', 'src', 'a2.txt', 'a10.txt', 'link', 'zz.txt'];

  it('toont eerst de mappen en dan de bestanden, op naam, met het icoon van de lijst', async () => {
    const root = create();

    await shows(root, TOP);
    const icon = (name: string): string | null | undefined => row(root, name).querySelector(':scope > app-icon')?.getAttribute('data-icon');

    expect(['demo', 'docs', 'lib', 'a2.txt', 'link'].map(icon)).toEqual(['repository', 'folder', 'folder', 'file', 'file']);
    expect(row(root, 'docs').getAttribute('aria-expanded')).toBe('false');
    expect(row(root, 'a2.txt').hasAttribute('aria-expanded')).toBe(false);
    expect(row(root, 'lib').hasAttribute('aria-expanded')).toBe(false);
    expect(row(root, 'lib').title).toContain('submodule');
    expect(root.querySelector('[role=tree]')?.getAttribute('aria-label')).toBe('Files');
  });

  it('opent een bestand of symlink met een klik, gaat naar een map, en doet niets met een submodule', async () => {
    const root = create();

    await shows(root, TOP);

    for (const name of ['a2.txt', 'link', 'docs', 'lib']) {
      row(root, name).click();
    }

    expect(opened).toEqual(['a2.txt', 'link']);
    expect(navigated).toEqual(['docs']);
  });

  it('kiest het open bestand, zet de mappen erboven open en schuift het in beeld', async () => {
    const scrolled: string[] = [];

    HTMLElement.prototype.scrollIntoView = function (this: HTMLElement): void {
      scrolled.push(this.textContent?.trim() ?? '');
    };

    try {
      const root = create('src/inner', 'src/inner/deep.go');

      await shows(root, ['demo', 'docs', 'lib', 'src', 'inner', 'deep.go', 'main.go', 'a2.txt', 'a10.txt', 'link', 'zz.txt']);
      const selected = (): string[] => items(root).filter((candidate) => candidate.getAttribute('aria-selected') === 'true').map((candidate) => candidate.textContent.trim());

      expect(selected()).toEqual(['deep.go']);
      expect(row(root, 'deep.go').classList).toContain('tree__row--current');
      expect([row(root, 'src').getAttribute('aria-expanded'), row(root, 'inner').getAttribute('aria-expanded')]).toEqual(['true', 'true']);
      expect(row(root, 'deep.go').tabIndex).toBe(0);
      await vi.waitFor(() => expect(scrolled).toEqual(['deep.go']));

      // Dichtklappen schuift niet opnieuw, en een ander bestand in een dichte map zet die weer open.
      row(root, 'src').querySelector('button')!.click();
      await shows(root, TOP);
      expect(scrolled).toEqual(['deep.go']);

      fixture.componentRef.setInput('current', 'src');
      fixture.componentRef.setInput('file', 'src/main.go');
      await vi.waitFor(() => expect(selected()).toEqual(['main.go']));
      await vi.waitFor(() => expect(scrolled).toEqual(['deep.go', 'main.go']));
    } finally {
      delete (HTMLElement.prototype as Partial<HTMLElement>).scrollIntoView;
    }
  });

  it('klapt na een andere commit weer open tot het open bestand', async () => {
    const root = create('src', 'src/main.go');
    const expected = ['demo', 'docs', 'lib', 'src', 'inner', 'main.go', 'a2.txt', 'a10.txt', 'link', 'zz.txt'];

    await shows(root, expected);
    fixture.componentRef.setInput('rev', 'b'.repeat(40));

    await vi.waitFor(() => expect(backend.browseTree).toHaveBeenCalledWith('C:\\demo', 'b'.repeat(40), 'src'));
    await shows(root, expected);
  });

  it('toont hoogstens de grens per map, met als laatste regel hoeveel er meer zijn', async () => {
    folders[''] = Array.from({ length: TREE_LIMIT + 3 }, (_, index) => item(`f${index}.txt`));
    const root = create();

    await vi.waitFor(() => expect(items(root)).toHaveLength(TREE_LIMIT + 2));
    expect(names(root).slice(-2)).toEqual([`f${TREE_LIMIT - 1}.txt`, 'and 3 more: open the folder']);

    items(root).at(-1)!.click();
    expect(navigated).toEqual(['']);
    expect(opened).toEqual([]);

    // Het open bestand blijft te zien, ook voorbij de grens.
    fixture.componentRef.setInput('file', `f${TREE_LIMIT + 1}.txt`);
    await vi.waitFor(() => expect(names(root).slice(-2)).toEqual([`f${TREE_LIMIT + 1}.txt`, 'and 2 more: open the folder']));
  });

  it('gaat met de pijltjes langs de regels, klapt open en dicht, en opent met Enter', async () => {
    const root = create();

    await shows(root, TOP);
    const focused = (): string => document.activeElement?.textContent?.trim() ?? '';
    const tabStops = (): string[] => items(root).filter((candidate) => candidate.tabIndex === 0).map((candidate) => candidate.textContent.trim());
    const press = async (key: string): Promise<void> => {

      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });

      document.activeElement!.dispatchEvent(event);
      expect(event.defaultPrevented).toBe(true);
      await fixture.whenStable();
    };

    expect(tabStops()).toEqual(['demo']);
    items(root)[0].focus();

    await press('ArrowDown');
    expect(focused()).toBe('docs');
    expect(tabStops()).toEqual(['docs']);
    await press('ArrowUp');
    await press('ArrowUp');
    expect(focused()).toBe('demo');

    await press('End');
    expect(focused()).toBe('zz.txt');
    await press('Home');
    await press('ArrowDown');

    await press('ArrowRight');
    await shows(root, ['demo', 'docs', 'gids.md', 'lib', 'src', 'a2.txt', 'a10.txt', 'link', 'zz.txt']);
    expect(focused()).toBe('docs');
    await press('ArrowRight');
    expect(focused()).toBe('gids.md');

    // Vanaf een bestand gaat links naar de map erboven, en nog eens klapt die dicht.
    await press('ArrowLeft');
    expect(focused()).toBe('docs');
    await press('ArrowLeft');
    await shows(root, TOP);

    await press('Enter');
    expect(navigated).toEqual(['docs']);
    await press('End');
    await press('Enter');
    expect(opened).toEqual(['zz.txt']);
  });
});
