import { composeMessage, splitMessage } from './commit-message';

describe('composeMessage', () => {
  it('zet een lege regel tussen samenvatting en toelichting', () => {
    expect(composeMessage(' Titel ', '\nRegel 1\nRegel 2\n')).toBe('Titel\n\nRegel 1\nRegel 2');
  });

  it('laat de toelichting weg als die leeg is', () => {
    expect(composeMessage('Titel', '  \n ')).toBe('Titel');
  });
});

describe('splitMessage', () => {
  it('is het omgekeerde van composeMessage', () => {
    expect(splitMessage('Titel\n\nRegel 1\nRegel 2')).toEqual({ summary: 'Titel', description: 'Regel 1\nRegel 2' });
  });

  it('kan met CRLF en zonder toelichting', () => {
    expect(splitMessage('Titel\r\n\r\nBody')).toEqual({ summary: 'Titel', description: 'Body' });
    expect(splitMessage('Alleen titel')).toEqual({ summary: 'Alleen titel', description: '' });
  });
});
