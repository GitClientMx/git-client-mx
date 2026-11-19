import { requestText } from './pull-request-text';

describe('requestText', () => {
  it('haalt de titel uit het merge-bericht van het dossier en laat de rest de beschrijving zijn', () => {
    expect(requestText("Merge branch 'agent/rate': Add rate limiting\n\nWhy:\n- Add rate limiting to the login", 'agent/rate')).toEqual({
      title: 'Add rate limiting',
      body: 'Why:\n- Add rate limiting to the login',
    });
  });

  it('neemt zonder dat patroon de eerste regel als titel', () => {
    expect(requestText('Fix the build\r\n\r\nIt broke.', 'agent/x')).toEqual({ title: 'Fix the build', body: 'It broke.' });
  });

  it('valt terug op de branch zonder bruikbare tekst', () => {
    expect(requestText('', 'agent/x')).toEqual({ title: 'agent/x', body: '' });
    expect(requestText("Merge branch 'agent/x'", 'agent/x')).toEqual({ title: 'agent/x', body: '' });
  });
});
