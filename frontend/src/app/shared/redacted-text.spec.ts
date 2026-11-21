import { splitRedacted } from './redacted-text';

describe('splitRedacted', () => {

  it('markeert elke plek van een geheim en laat de rest staan', () => {
    const text = 'url = https://jan:<redacted>@github.com and <redacted>';

    const segments = splitRedacted(text);

    expect(segments.map((segment) => segment.redacted)).toEqual([false, true, false, true]);
    expect(segments.map((segment) => segment.text).join('')).toBe(text);
  });

  it('geeft één stuk voor een tekst zonder geheim, en niets voor een lege tekst', () => {
    expect(splitRedacted('gewoon')).toEqual([{ text: 'gewoon', redacted: false }]);
    expect(splitRedacted('')).toEqual([]);
  });
});
