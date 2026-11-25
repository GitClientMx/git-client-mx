import { AppError } from './app-error';
import { checkedWebUrl } from './web-url';

describe('checkedWebUrl', () => {
  it('laat http en https met een host door', () => {
    expect(checkedWebUrl('https://codeberg.org/a/b/pulls/3')).toBe('https://codeberg.org/a/b/pulls/3');
    expect(checkedWebUrl('http://forge.local:3000/x')).toBe('http://forge.local:3000/x');
  });

  it('weigert gevaarlijke en vreemde schema\'s', () => {
    const urls = ['ms-msdt:/id PCWDiagnostic', 'search-ms:query=x', 'c:/x.exe', 'C:\\x.exe', 'file:///c:/x.exe', 'javascript:alert(1)', 'data:text/html,x', 'ftp://h/x'];

    for (const url of urls) {
      expect(() => checkedWebUrl(url), url).toThrowError(AppError);
    }
  });

  it('weigert een schema dat met een tab is verborgen', () => {
    expect(() => checkedWebUrl('java\tscript:alert(1)')).toThrowError(AppError);
  });

  it('weigert lege, relatieve en hostloze adressen', () => {
    for (const url of ['', '/pull/3', 'example.com/x', 'https://']) {
      expect(() => checkedWebUrl(url), url).toThrowError(AppError);
    }
  });
});
