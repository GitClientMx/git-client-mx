import { describe, expect, it } from 'vitest';

import { parseTrayAction } from './tray-action';

describe('parseTrayAction', () => {

  it('kent de acties die het venster uitvoert', () => {
    expect(parseTrayAction('fetch')).toEqual({ kind: 'fetch' });
    expect(parseTrayAction('settings')).toEqual({ kind: 'settings' });
    expect(parseTrayAction('terminal')).toEqual({ kind: 'terminal' });
    expect(parseTrayAction('cockpit')).toEqual({ kind: 'cockpit' });
    expect(parseTrayAction('update')).toEqual({ kind: 'update' });
  });

  it('haalt het pad uit een recente repository, ook met een dubbele punt erin', () => {
    expect(parseTrayAction('open:C:\\code\\app')).toEqual({ kind: 'open', path: 'C:\\code\\app' });
  });

  it('negeert wat het niet kent', () => {
    expect(parseTrayAction('')).toBeNull();
    expect(parseTrayAction('open:')).toBeNull();
    expect(parseTrayAction('quit')).toBeNull();
  });
});
