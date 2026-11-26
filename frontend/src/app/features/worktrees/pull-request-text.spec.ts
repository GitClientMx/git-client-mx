import { requestText, withTemplate } from './pull-request-text';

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

describe('withTemplate', () => {
  it('puts the description under the first description heading', () => {
    expect(withTemplate('## Description\n\n## Checklist\n- [ ] Tests', 'Adds rate limiting.')).toBe(
      '## Description\n\nAdds rate limiting.\n\n## Checklist\n- [ ] Tests\n',
    );
  });

  it('puts the description below a template without such a heading', () => {
    expect(withTemplate('Fixes #\n', 'Adds rate limiting.')).toBe('Fixes #\n\nAdds rate limiting.\n');
  });

  it('keeps the description without a template and the template without a description', () => {
    expect(withTemplate('', 'Body')).toBe('Body');
    expect(withTemplate('## Summary', '')).toBe('## Summary\n');
  });
});
