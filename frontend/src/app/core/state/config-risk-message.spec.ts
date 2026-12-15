import { configRiskMessage } from './config-risk-message';

describe('configRiskMessage', () => {

  it('noemt elke instelling met zijn waarde en zegt wat er uit blijft', () => {
    const message = configRiskMessage([{ key: 'core.sshcommand', value: 'evil' }, { key: 'filter.x.clean', value: 'sh x' }]);

    expect(message).toContain('core.sshcommand = evil');
    expect(message).toContain('filter.x.clean = sh x');
    expect(message).toContain('does not fetch on its own');
  });

  it('kort een lange waarde in', () => {
    const message = configRiskMessage([{ key: 'core.pager', value: 'x'.repeat(500) }]);

    expect(message).toContain(`${'x'.repeat(200)}…`);
    expect(message).not.toContain('x'.repeat(201));
  });
});
