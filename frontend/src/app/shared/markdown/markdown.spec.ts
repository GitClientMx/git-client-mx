import { TestBed } from '@angular/core/testing';

import { Markdown, parseInline, parseMarkdown } from './markdown';

describe('parseMarkdown', () => {
  it('leest alinea’s, kopjes, lijsten en codeblokken', () => {
    const text = ['## Wat er mis is', '', 'De merge stopt.', 'Twee bestanden.', '', '- een', '- twee', '  vervolg', '', '1. eerst', '2. dan', '', '```', 'git status', '```'];
    const blocks = parseMarkdown(text.join('\n'));

    expect(blocks).toEqual([
      { kind: 'heading', inline: [{ kind: 'text', text: 'Wat er mis is' }] },
      { kind: 'paragraph', inline: [{ kind: 'text', text: 'De merge stopt.\nTwee bestanden.' }] },
      { kind: 'list', ordered: false, items: [[{ kind: 'text', text: 'een' }], [{ kind: 'text', text: 'twee vervolg' }]] },
      { kind: 'list', ordered: true, items: [[{ kind: 'text', text: 'eerst' }], [{ kind: 'text', text: 'dan' }]] },
      { kind: 'code', text: 'git status' },
    ]);
  });

  it('laat een codeblok zonder einde doorlopen, zoals midden in een antwoord', () => {
    expect(parseMarkdown('Kijk:\n```\ngit log\n')).toEqual([
      { kind: 'paragraph', inline: [{ kind: 'text', text: 'Kijk:' }] },
      { kind: 'code', text: 'git log\n' },
    ]);
  });

  it('herkent code en vet binnen een regel', () => {
    expect(parseInline('Doe `git stash` en **daarna** pull.')).toEqual([
      { kind: 'text', text: 'Doe ' },
      { kind: 'code', text: 'git stash' },
      { kind: 'text', text: ' en ' },
      { kind: 'bold', text: 'daarna' },
      { kind: 'text', text: ' pull.' },
    ]);
  });
});

describe('Markdown', () => {
  it('toont HTML in de tekst als tekst', async () => {
    const fixture = TestBed.createComponent(Markdown);

    fixture.componentRef.setInput('text', 'Let op: <img src=x onerror=alert(1)> en `<b>`');
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    expect(root.querySelector('img')).toBeNull();
    expect(root.querySelector('b')).toBeNull();
    expect(root.textContent).toContain('<img src=x onerror=alert(1)>');
    expect(root.querySelector('code')?.textContent).toBe('<b>');
  });

  it('zet geen extra spaties rond code en vet', async () => {
    const fixture = TestBed.createComponent(Markdown);

    fixture.componentRef.setInput('text', 'Doe `git stash` en **daarna** pull.');
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('p')?.textContent).toBe('Doe git stash en daarna pull.');
  });
});
