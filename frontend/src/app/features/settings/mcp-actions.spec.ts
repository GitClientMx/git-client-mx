import { AuditEntry } from '../../core/wails/backend';
import { ACTION_GROUPS, ACTIONS, offThisWeek, usageByAction, usageText } from './mcp-actions';

function entry(over: Partial<AuditEntry> = {}): AuditEntry {

  return {
    at: new Date('2026-11-30T12:00:00Z'),
    client: 'claude-code',
    tool: 'push',
    repository: 'demo',
    title: 'Push main',
    outcome: 'done',
    detail: '',
    quoteLabel: '',
    quote: '',
    count: 1,
    ...over,
  };
}

describe('mcp-actions', () => {
  const now = new Date('2026-11-30T13:00:00Z');

  it('zet elke actie voor een MCP-client in precies één groep', () => {
    const grouped = ACTION_GROUPS.flatMap((group) => group.keys);

    expect([...grouped].sort()).toEqual(ACTIONS.map((item) => item.key).sort());
  });

  it('telt de laatste week per groep, in aanvragen, en apart wat tegen een uitgezette groep aanliep', () => {
    const usage = usageByAction(
      [
        entry({ tool: 'push', count: 3 }),
        entry({ tool: 'fetch', outcome: 'disabled', count: 0 }),
        entry({ tool: 'get_status' }),
        entry({ tool: 'commit', at: new Date('2026-11-01T12:00:00Z') }),
      ],
      { push: 'sync', fetch: 'sync', commit: 'commit' },
      now,
    );

    expect(usage.get('sync')).toEqual({ asked: 4, off: 1 });
    expect(usage.has('commit')).toBe(false);
  });

  it('zegt hoe vaak, of in amber dat het gevraagd werd terwijl het uit stond', () => {
    expect(usageText(undefined, true)).toEqual({ text: '—', warn: false });
    expect(usageText({ asked: 12, off: 0 }, true)).toEqual({ text: '12× this week', warn: false });
    expect(usageText({ asked: 9, off: 9 }, false)).toEqual({ text: 'asked 9× while off', warn: true });
    // Staat hij nu aan, dan is wat ooit uit stond geschiedenis.
    expect(usageText({ asked: 9, off: 9 }, true)).toEqual({ text: '9× this week', warn: false });
  });

  it('telt voor de zijbalk wat deze week tegen een uitgezette groep aanliep', () => {
    expect(offThisWeek([entry({ outcome: 'disabled', count: 6 }), entry({ outcome: 'disabled', at: new Date('2026-10-01T00:00:00Z') }), entry()], now)).toBe(6);
  });
});
