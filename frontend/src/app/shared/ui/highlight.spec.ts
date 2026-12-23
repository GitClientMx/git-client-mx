import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { Highlight, highlightParts, wordParts } from './highlight';

@Component({
  selector: 'app-host',
  imports: [Highlight],
  template: `@for (line of lines; track $index) {<p [class.on]="selected() === $index"><app-highlight [text]="line" [find]="find()" /></p>}`,
})
class Host {

  readonly lines = ['een Naald en een naald', 'geen treffer', 'naald'];
  readonly selected = signal(0);
  readonly find = signal<RegExp | readonly string[] | null>(/naald/gi);
}

describe('Highlight', () => {
  it('knipt een regel rond wat het patroon raakte', () => {
    expect(highlightParts('een Naald en een naald', /naald/gi)).toEqual([
      { text: 'een ', hit: false },
      { text: 'Naald', hit: true },
      { text: ' en een ', hit: false },
      { text: 'naald', hit: true },
    ]);
    expect(highlightParts('niets', null)).toEqual([{ text: 'niets', hit: false }]);
    expect(highlightParts('', /x/g)).toEqual([{ text: '', hit: false }]);
  });

  it('licht de eerste plek van elk woord op, zonder op hoofdletters te letten', () => {
    expect(wordParts('Switch Branch', ['bra', 'sw'])).toEqual([
      { text: 'Sw', hit: true },
      { text: 'itch ', hit: false },
      { text: 'Bra', hit: true },
      { text: 'nch', hit: false },
    ]);
    expect(wordParts('Fetch', [])).toEqual([{ text: 'Fetch', hit: false }]);
  });

  it('toont de treffers als mark', async () => {
    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    expect([...root.querySelectorAll('mark')].map((mark) => mark.textContent)).toEqual(['Naald', 'naald', 'naald']);
    expect(root.querySelectorAll('p')[1].textContent).toBe('geen treffer');

    fixture.componentInstance.find.set(['treffer']);
    await fixture.whenStable();
    expect([...root.querySelectorAll('mark')].map((mark) => mark.textContent)).toEqual(['treffer']);
  });

  it('rekent niet opnieuw als alleen de lijst eromheen verandert, zoals bij een pijltoets', async () => {
    const pattern = /naald/gi;
    const fixture = TestBed.createComponent(Host);

    fixture.componentInstance.find.set(pattern);
    await fixture.whenStable();

    const exec = vi.spyOn(pattern, 'exec');

    fixture.componentInstance.selected.set(2);
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelectorAll('p')[2].classList).toContain('on');
    expect(exec).not.toHaveBeenCalled();
  });
});
