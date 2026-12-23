import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';

import { FileItem, FileView, Files, FolderItem } from './files';
import { TreeNode } from '../paths';

const BADGE = { letter: 'M', title: 'Modified', tone: 'modified' } as const;

function item(path: string, lines: FileItem['lines'] = null): FileItem {

  return { path, origPath: '', badge: BADGE, lines, source: path };
}

@Component({
  imports: [Files],
  template: `<app-files label="Files" [items]="items" [view]="view()" [selected]="selected()" />`,
})
class Host {

  readonly items = [item('src/app/a.ts', { added: 3, deleted: 1 }), item('src/app/b.ts'), item('src/lib/c.ts'), item('README.md')];
  readonly view = signal<FileView>('list');
  readonly selected = signal<string | null>(null);
}

/** De beschermde helpers van de lijst, om te zien of ze hun uitkomst bewaren. */
interface FilesInside {
  factsOf: (file: FileItem) => unknown;
  folder: (node: TreeNode<FileItem>) => FolderItem;
  nodes: () => TreeNode<FileItem>[];
}

describe('Files', () => {
  async function render(): Promise<{ host: Host; root: HTMLElement; inside: FilesInside; stable: () => Promise<void> }> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    return {
      host: fixture.componentInstance,
      root: fixture.nativeElement as HTMLElement,
      inside: fixture.debugElement.query(By.directive(Files)).componentInstance as unknown as FilesInside,
      stable: () => fixture.whenStable(),
    };
  }

  const texts = (
    root: HTMLElement,
    selector: string,
  ): (string | undefined)[] => [...root.querySelectorAll(selector)].map((element) => element.textContent?.trim());

  it('toont naam, map en staafjes per bestand', async () => {
    const { root } = await render();

    expect(texts(root, '.file__name')).toEqual(['a.ts', 'b.ts', 'c.ts', 'README.md']);
    expect(texts(root, '.file__dir')).toEqual(['src/app', 'src/app', 'src/lib']);
    expect([...root.querySelectorAll('.file')][0].querySelectorAll('.file__bar--added')).toHaveLength(4);
    expect([...root.querySelectorAll('.file')][1].querySelector('.file__bars')).toBeNull();
  });

  it('telt in de boom de bestanden per map, ook in submappen', async () => {
    const { host, root, stable } = await render();

    host.view.set('tree');
    await stable();

    expect(texts(root, '.folder__name')).toEqual(['src', 'app', 'lib']);
    expect(texts(root, '.folder__count')).toEqual(['3', '2', '1']);
  });

  it('rekent een regel en een map niet opnieuw uit als alleen de keuze verandert', async () => {
    const { host, inside, stable } = await render();

    host.view.set('tree');
    await stable();

    const file = host.items[0];
    const facts = inside.factsOf(file);
    const src = inside.nodes()[0];
    const folder = inside.folder(src);

    expect(folder.paths).toEqual(['src/app/a.ts', 'src/app/b.ts', 'src/lib/c.ts']);

    host.selected.set('src/app/b.ts');
    await stable();

    expect(inside.factsOf(file)).toBe(facts);
    expect(inside.folder(src)).toBe(folder);
  });
});
