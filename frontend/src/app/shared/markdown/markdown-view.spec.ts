import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { ImageLoader, MarkdownView } from './markdown-view';

@Component({
  imports: [MarkdownView],
  template: `<app-markdown-view [text]="text()" [loadImage]="loader()" (follow)="followed.push($event)" />`,
})
class Host {

  readonly text = signal('');
  readonly loader = signal<ImageLoader | null>(null);
  readonly followed: string[] = [];
}

describe('MarkdownView', () => {
  function render(text: string, loader: ImageLoader | null = null): { root: HTMLElement; host: Host } {

    const fixture = TestBed.createComponent(Host);

    fixture.componentInstance.text.set(text);
    fixture.componentInstance.loader.set(loader);
    fixture.detectChanges();

    return { root: fixture.nativeElement as HTMLElement, host: fixture.componentInstance };
  }

  it('zet kopjes, lijsten, tabellen en code als elementen neer', () => {
    const { root } = render('# Titel\n\n- [x] klaar\n\n| a |\n|---|\n| 1 |\n\n```go\nfunc x() {}\n```\n');
    const heading = root.querySelector('[role=heading]')!;

    expect(heading.getAttribute('aria-level')).toBe('1');
    expect(heading.getAttribute('data-anchor')).toBe('titel');
    expect(heading.textContent?.trim()).toBe('Titel');
    expect(root.querySelector<HTMLInputElement>('.md__check')?.checked).toBe(true);
    expect(root.querySelector('td')?.textContent?.trim()).toBe('1');
    expect(root.querySelector('.md__block .tok-keyword')?.textContent).toBe('func');
  });

  it('laat HTML uit het bestand nooit werken', () => {
    const { root } = render('<img src="x" onerror="alert(1)">\n\nhallo <b onclick="alert(1)">vet</b>\n');

    expect(root.querySelector('img, b, [onerror], [onclick]')).toBeNull();
    expect(root.querySelector('.md__block--html')?.textContent).toContain('<img src="x" onerror="alert(1)">');
    expect(root.querySelector('.md__paragraph')?.textContent).toBe('hallo vet');
  });

  it('geeft een link zonder href, en meldt een klik met Enter of de muis', () => {
    const { root, host } = render('[gids](docs/guide.md) en [js](javascript:alert(1))');
    const [guide, script] = Array.from(root.querySelectorAll<HTMLElement>('.md__link'));

    expect(guide.hasAttribute('href')).toBe(false);
    guide.click();
    script.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    expect(host.followed).toEqual(['docs/guide.md', 'javascript:alert(1)']);
  });

  it('scrollt naar een kopje in het document, en meldt een anker dat er niet is', () => {
    const { root, host } = render('[naar boven](#Mijn-kopje) [weg](#weg)\n\n## Mijn kopje\n');
    const heading = root.querySelector<HTMLElement>('[data-anchor="mijn-kopje"]')!;
    const scrolled = vi.fn();

    heading.scrollIntoView = scrolled;
    const [up, gone] = Array.from(root.querySelectorAll<HTMLElement>('.md__link'));

    up.click();
    gone.click();
    expect(scrolled).toHaveBeenCalledTimes(1);
    expect(host.followed).toEqual(['#weg']);
  });

  it('haalt afbeeldingen via de loader, en toont de alt-tekst als die er niet is', async () => {
    const loader = vi.fn<ImageLoader>((src) => Promise.resolve(src === 'logo.png' ? 'data:image/png;base64,AAAA' : null));
    const fixture = TestBed.createComponent(Host);

    fixture.componentInstance.text.set('![Logo](logo.png) ![Badge](https://example.org/b.svg) ![Logo](logo.png)');
    fixture.componentInstance.loader.set(loader);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const root = fixture.nativeElement as HTMLElement;

    expect(loader).toHaveBeenCalledTimes(2);
    expect(Array.from(root.querySelectorAll('img')).map((image) => image.getAttribute('src'))).toEqual(['data:image/png;base64,AAAA', 'data:image/png;base64,AAAA']);
    expect(root.querySelector('.md__missing')?.textContent).toBe('Badge');
  });

  it('toont zonder loader alleen de alt-tekst', () => {
    const { root } = render('![Schema](schema.png)');

    expect(root.querySelector('img')).toBeNull();
    expect(root.querySelector('.md__missing')?.textContent).toBe('Schema');
  });
});
