import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ConfigLine } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { matchesConfig, showConfig } from './config-dialog';

function line(overrides: Partial<ConfigLine>): ConfigLine {

  return {
    key: 'user.name',
    value: 'Jan',
    hasValue: true,
    hidden: false,
    scope: 'global',
    file: '/home/jan/.gitconfig',
    origin: 'file:/home/jan/.gitconfig',
    risky: false,
    overridden: false,
    ...overrides,
  };
}

const LINES: ConfigLine[] = [
  line({ overridden: true }),
  line({ value: 'Jan Lokaal', scope: 'local', file: '/repo/.git/config', origin: 'file:/repo/.git/config' }),
  line({ key: 'core.editor', value: 'code --wait', scope: 'local', file: '/repo/.git/config', risky: true }),
  line({ key: 'remote.origin.url', value: 'https://jan:<redacted>@example.com/x.git', scope: 'local', hidden: true, file: '/repo/.git/config' }),
  line({ key: 'core.ignorecase', value: '', hasValue: false, scope: 'system', file: 'C:/Program Files/Git/etc/gitconfig' }),
];

describe('Git config', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.listConfig.mockResolvedValue({ lines: LINES });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  function dialogElement(): HTMLElement {

    return document.querySelector('.cdk-dialog-container') as HTMLElement;
  }

  it('filtert op sleutel, waarde, bestand en scope', () => {
    expect(matchesConfig(LINES[1], 'LOKAAL', '')).toBe(true);
    expect(matchesConfig(LINES[1], 'core', '')).toBe(false);
    expect(matchesConfig(LINES[2], '.git/config', '')).toBe(true);
    expect(matchesConfig(LINES[2], '', 'global')).toBe(false);
    expect(matchesConfig(LINES[2], ' editor ', 'local')).toBe(true);
    expect(matchesConfig(LINES[0], '', '')).toBe(true);
  });

  it('toont per regel sleutel, waarde, scope en bestand, met labels', async () => {
    const closed = showConfig(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(dialogElement().querySelectorAll('.config__line').length).toBe(5));

    const text = dialogElement().textContent ?? '';

    expect(backend.listConfig).toHaveBeenCalledWith(REPOSITORY.root);
    expect(text).toContain('Jan Lokaal');
    expect(text).toContain('/repo/.git/config');
    expect(text).toContain('overridden');
    expect(text).toContain('starts a program');
    expect(text).toContain('(no value, which means on)');
    expect(text).toContain('https://jan:<redacted>@example.com/x.git');
    expect(text).toContain('5 of 5 settings');

    (dialogElement().querySelector('button') as HTMLButtonElement).click();
    await closed;
  });

  it('filtert de lijst met het zoekveld en de scope', async () => {
    const closed = showConfig(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(dialogElement().querySelectorAll('.config__line').length).toBe(5));

    const search = dialogElement().querySelector('input[type="search"]') as HTMLInputElement;

    search.value = 'core.';
    search.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(dialogElement().querySelectorAll('.config__line').length).toBe(2));

    const scope = dialogElement().querySelector('select') as HTMLSelectElement;

    scope.value = 'system';
    scope.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(dialogElement().querySelectorAll('.config__line').length).toBe(1));
    expect(dialogElement().textContent).toContain('core.ignorecase');
    expect(dialogElement().textContent).toContain('1 of 5 settings');

    search.value = 'bestaat niet';
    search.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(dialogElement().textContent).toContain('No setting matches.'));

    (dialogElement().querySelector('.dialog__actions button') as HTMLButtonElement).click();
    await closed;
  });

  it('zegt wat er misging als de config niet te lezen is', async () => {
    backend.listConfig.mockRejectedValue(new AppError('git_failed', 'fatal: bad config line 1'));

    const closed = showConfig(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(dialogElement().querySelector('[role="alert"]')).not.toBeNull());

    expect(dialogElement().textContent).toContain('bad config line 1');
    (dialogElement().querySelector('.dialog__actions button') as HTMLButtonElement).click();
    await closed;
  });
});
