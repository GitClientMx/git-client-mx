import { IssueLinkConfig, linkIssues } from './issue-links';

const CONFIG: IssueLinkConfig = {
  forgeUrl: 'https://codeberg.org/o/r/issues/{id}',
  trackers: [
    { prefix: 'PROJ', url: 'https://jira.example/browse/{id}' },
    { prefix: 'ENG', url: 'https://linear.example/issue/{id}' },
  ],
};

describe('linkIssues', () => {
  it('maakt #123 een link naar de forge en PROJ-45 een link naar de tracker', () => {
    expect(linkIssues('Fix retry (#123), see PROJ-45', CONFIG)).toEqual([
      { text: 'Fix retry (' },
      { text: '#123', url: 'https://codeberg.org/o/r/issues/123' },
      { text: '), see ' },
      { text: 'PROJ-45', url: 'https://jira.example/browse/PROJ-45' },
    ]);
  });

  it('laat tekst zonder verwijzing heel, en geeft niets bij lege tekst', () => {
    expect(linkIssues('gewoon een bericht', CONFIG)).toEqual([{ text: 'gewoon een bericht' }]);
    expect(linkIssues('', CONFIG)).toEqual([]);
  });

  it('negeert een # in een woord, een adres of een kleur', () => {
    const text = 'a#1 https://x.example/#2 &#3 ##4';

    expect(linkIssues(text, CONFIG)).toEqual([{ text }]);
  });

  it('negeert een sleutel van een tracker die niet is ingesteld, en een kleine letter', () => {
    expect(linkIssues('OTHER-9 proj-4 XPROJ-1', CONFIG)).toEqual([{ text: 'OTHER-9 proj-4 XPROJ-1' }]);
  });

  it('maakt #123 geen link zonder forge, maar PROJ-45 nog wel', () => {
    expect(linkIssues('#5 en ENG-6', { ...CONFIG, forgeUrl: '' })).toEqual([{ text: '#5 en ' }, { text: 'ENG-6', url: 'https://linear.example/issue/ENG-6' }]);
  });

  it('doet niets zonder forge en zonder trackers', () => {
    expect(linkIssues('#5 PROJ-1', { forgeUrl: '', trackers: [] })).toEqual([{ text: '#5 PROJ-1' }]);
  });

  it('leest speciale tekens in een voorvoegsel letterlijk', () => {
    const config = { forgeUrl: '', trackers: [{ prefix: 'A+B', url: 'https://x.example/{id}' }] };

    expect(linkIssues('AAB-1 A+B-2', config)).toEqual([{ text: 'AAB-1 ' }, { text: 'A+B-2', url: 'https://x.example/A+B-2' }]);
  });
});
