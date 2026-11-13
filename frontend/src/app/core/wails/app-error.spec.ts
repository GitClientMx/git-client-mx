import { AppError, toAppError } from './app-error';

describe('toAppError', () => {
  it('neemt code en detail over uit de cause van een Wails-fout', () => {
    const error = toAppError(new Error('git_failed: fatal: kapot', { cause: { code: 'git_failed', detail: 'fatal: kapot' } }));

    expect(error.code).toBe('git_failed');
    expect(error.detail).toBe('fatal: kapot');
  });

  it('accepteert een cause zonder detail', () => {
    const error = toAppError(new Error('not_repository', { cause: { code: 'not_repository' } }));

    expect(error.code).toBe('not_repository');
    expect(error.detail).toBe('');
  });

  it('maakt van een onbekende code unknown, met behoud van het detail', () => {
    const error = toAppError(new Error('x', { cause: { code: 'nieuw_in_go', detail: 'iets' } }));

    expect(error.code).toBe('unknown');
    expect(error.detail).toBe('iets');
  });

  it('maakt van een fout zonder cause unknown met de melding als detail', () => {
    const error = toAppError(new TypeError('Failed to fetch'));

    expect(error.code).toBe('unknown');
    expect(error.detail).toBe('Failed to fetch');
  });

  it('maakt van een geannuleerde aanroep cancelled', () => {
    const cancel = new Error('Promise cancelled');

    cancel.name = 'CancelError';

    expect(toAppError(cancel).code).toBe('cancelled');
  });

  it('kent de codes van branches en sync', () => {
    expect(toAppError(new Error('x', { cause: { code: 'needs_strategy' } })).code).toBe('needs_strategy');
    expect(toAppError(new Error('x', { cause: { code: 'push_rejected' } })).code).toBe('push_rejected');
  });

  it('laat een AppError ongemoeid', () => {
    const original = new AppError('cancelled', '');

    expect(toAppError(original)).toBe(original);
  });

  it('kan ook met iets dat geen Error is', () => {
    expect(toAppError('kapot').detail).toBe('kapot');
  });
});
