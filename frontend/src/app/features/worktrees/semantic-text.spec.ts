import { SemanticWarning } from '../../core/wails/backend';
import { otherAgent, semanticShort, semanticTitle } from './semantic-text';

const WARNING: SemanticWarning = {
  first: { name: 'one', path: 'C:\\one', branch: 'agent/one' },
  second: { name: 'two', path: 'C:\\two', branch: 'agent/two' },
  command: 'go build ./...',
  exitCode: 1,
  output: 'undefined: Foo',
  reason: '',
};

describe('semantic-text', () => {

  it('noemt het paar en de andere agent', () => {
    expect(semanticTitle(WARNING)).toBe('one and two cannot build together');
    expect(otherAgent(WARNING, 'C:\\one')).toBe('two');
    expect(otherAgent(WARNING, 'C:\\two')).toBe('one');
    expect(semanticShort(WARNING, 'C:\\two')).toBe('Cannot build together with one');
  });
});
