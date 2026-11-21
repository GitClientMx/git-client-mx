import { ScopeFile, ScopeReason } from '../../core/wails/backend';
import { scopeReasonLabel, scopeText } from './dossier-scope-text';

describe('dossier-scope-text', () => {
  const file = (reason: ScopeReason): ScopeFile => ({ path: 'a.txt', reason });

  it('noemt de reden van elk soort bestand', () => {
    expect(scopeReasonLabel(file(ScopeReason.ScopeLockfile))).toBe('lockfile');
    expect(scopeReasonLabel(file(ScopeReason.ScopeReformat))).toBe('only reformatted');
    expect(scopeReasonLabel(file(ScopeReason.ScopeOtherDir))).toBe('other folder');
    expect(scopeReasonLabel(file('onbekend' as ScopeReason))).toBe('outside the request');
  });

  it('telt de bestanden, enkel en meervoud', () => {
    expect(scopeText([file(ScopeReason.ScopeLockfile)])).toBe('1 file outside the files the request names');
    expect(scopeText([file(ScopeReason.ScopeLockfile), file(ScopeReason.ScopeOtherDir)])).toBe('2 files outside the files the request names');
  });
});
