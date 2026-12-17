import { anchorOf, decodeEntities, linkTarget, parseDocument, repositoryPath } from './markdown-document';

describe('parseDocument', () => {
  it('leest kopjes met hun anker, alinea’s met opmaak en een regel', () => {
    const blocks = parseDocument('# Git Client MX\n\nEen **snelle** _client_ met ~~oude~~ `code`.\n\n---\n\n## Git Client MX\n');

    expect(blocks).toEqual([
      { kind: 'heading', depth: 1, anchor: 'git-client-mx', inline: [{ kind: 'text', text: 'Git Client MX' }] },
      {
        kind: 'paragraph',
        inline: [
          { kind: 'text', text: 'Een ' },
          { kind: 'strong', children: [{ kind: 'text', text: 'snelle' }] },
          { kind: 'text', text: ' ' },
          { kind: 'em', children: [{ kind: 'text', text: 'client' }] },
          { kind: 'text', text: ' met ' },
          { kind: 'del', children: [{ kind: 'text', text: 'oude' }] },
          { kind: 'text', text: ' ' },
          { kind: 'code', text: 'code' },
          { kind: 'text', text: '.' },
        ],
      },
      { kind: 'rule' },
      // Een tweede kopje met dezelfde tekst: GitHub zet er -1 achter.
      { kind: 'heading', depth: 2, anchor: 'git-client-mx-1', inline: [{ kind: 'text', text: 'Git Client MX' }] },
    ]);
  });

  it('leest links, afbeeldingen en een link zonder haken', () => {
    const [paragraph] = parseDocument('Zie [de gids](docs/guide.md "Gids") en ![logo](img/logo.png) op https://example.org');

    expect(paragraph).toEqual({
      kind: 'paragraph',
      inline: [
        { kind: 'text', text: 'Zie ' },
        { kind: 'link', href: 'docs/guide.md', title: 'Gids', children: [{ kind: 'text', text: 'de gids' }] },
        { kind: 'text', text: ' en ' },
        { kind: 'image', src: 'img/logo.png', alt: 'logo', title: '' },
        { kind: 'text', text: ' op ' },
        { kind: 'link', href: 'https://example.org', title: '', children: [{ kind: 'text', text: 'https://example.org' }] },
      ],
    });
  });

  it('leest lijsten met taken, citaten en tabellen', () => {
    const blocks = parseDocument('3. drie\n4. vier\n\n- [x] klaar\n- [ ] nog niet\n\n> Let op\n\n| Naam | Getal |\n|:-----|------:|\n| a | 1 |\n');

    expect(blocks).toEqual([
      {
        kind: 'list',
        ordered: true,
        start: 3,
        items: [
          { task: false, checked: false, blocks: [{ kind: 'plain', inline: [{ kind: 'text', text: 'drie' }] }] },
          { task: false, checked: false, blocks: [{ kind: 'plain', inline: [{ kind: 'text', text: 'vier' }] }] },
        ],
      },
      {
        kind: 'list',
        ordered: false,
        start: 1,
        items: [
          { task: true, checked: true, blocks: [{ kind: 'plain', inline: [{ kind: 'text', text: 'klaar' }] }] },
          { task: true, checked: false, blocks: [{ kind: 'plain', inline: [{ kind: 'text', text: 'nog niet' }] }] },
        ],
      },
      { kind: 'quote', blocks: [{ kind: 'paragraph', inline: [{ kind: 'text', text: 'Let op' }] }] },
      {
        kind: 'table',
        align: ['left', 'right'],
        header: [[{ kind: 'text', text: 'Naam' }], [{ kind: 'text', text: 'Getal' }]],
        rows: [[[{ kind: 'text', text: 'a' }], [{ kind: 'text', text: '1' }]]],
      },
    ]);
  });

  it('kleurt een codeblok in een taal die de kleurder kent, en laat een andere ongekleurd', () => {
    const [go, other] = parseDocument('```go\nfunc main() {}\n```\n\n```brainfuck\n+-\n```\n');

    expect(go).toEqual({ kind: 'code', lines: [[{ text: 'func', kind: 'keyword' }, { text: ' main() {}', kind: '' }]] });
    expect(other).toEqual({ kind: 'code', lines: [[{ text: '+-', kind: '' }]] });
  });

  it('maakt nooit HTML van de tekst: een blok blijft bron, van tags in een regel telt alleen <br>', () => {
    const blocks = parseDocument('<p align="center"><img src="x.png" onerror="alert(1)"></p>\n\nDruk <kbd>Ctrl</kbd><br>en <script>alert(1)</script> &amp; &#169; &onbekend;\n');

    expect(blocks).toEqual([
      { kind: 'html', text: '<p align="center"><img src="x.png" onerror="alert(1)"></p>' },
      {
        kind: 'paragraph',
        inline: [{ kind: 'text', text: 'Druk Ctrl' }, { kind: 'break' }, { kind: 'text', text: 'en alert(1) & © &onbekend;' }],
      },
    ]);
  });

  it('houdt code letterlijk, ook met tekens die op HTML lijken', () => {
    expect(parseDocument('`&amp; <b>`')).toEqual([{ kind: 'paragraph', inline: [{ kind: 'code', text: '&amp; <b>' }] }]);
  });
});

describe('anchorOf', () => {
  it('maakt ankers zoals GitHub', () => {
    expect(anchorOf('Hoe werkt het?')).toBe('hoe-werkt-het');
    expect(anchorOf('Café & co')).toBe('café--co');
    expect(anchorOf('v1.2 release_notes')).toBe('v12-release_notes');
  });
});

describe('decodeEntities', () => {
  it('zet bekende en genummerde tekens om en laat de rest staan', () => {
    expect(decodeEntities('a &lt;b&gt; &#x1F600; &#0; &bestaatniet;')).toBe('a <b> 😀 &#0; &bestaatniet;');
  });
});

describe('linkTarget', () => {
  it('kent ankers, webadressen en paden in de repository', () => {
    expect(linkTarget('#Snel-starten', 'docs/README.md')).toEqual({ kind: 'anchor', anchor: 'Snel-starten' });
    expect(linkTarget('HTTPS://example.org/x', 'README.md')).toEqual({ kind: 'web', url: 'HTTPS://example.org/x' });
    expect(linkTarget('../src/main%20file.go#L3', 'docs/README.md')).toEqual({ kind: 'repository', path: 'src/main file.go', directory: false, anchor: 'L3' });
    expect(linkTarget('/docs/', 'a/b/README.md')).toEqual({ kind: 'repository', path: 'docs', directory: true, anchor: '' });
    expect(linkTarget('./', 'README.md')).toEqual({ kind: 'repository', path: '', directory: true, anchor: '' });
  });

  it('opent niets buiten de repository of met een ander schema', () => {
    expect(linkTarget('../../buiten.md', 'docs/README.md')).toEqual({ kind: 'other' });
    expect(linkTarget('javascript:alert(1)', 'README.md')).toEqual({ kind: 'other' });
    expect(linkTarget('mailto:iemand@example.org', 'README.md')).toEqual({ kind: 'other' });
    expect(linkTarget('//example.org/x', 'README.md')).toEqual({ kind: 'other' });
  });
});

describe('repositoryPath', () => {
  it('gaat uit van de map van het bestand', () => {
    expect(repositoryPath('img/a.png', 'docs/README.md')).toBe('docs/img/a.png');
    expect(repositoryPath('', 'docs/README.md')).toBe('docs/README.md');
    expect(repositoryPath('..', 'README.md')).toBeNull();
  });
});
