import { ScopeFile, ScopeReason } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** Waarom een bestand buiten de genoemde bestanden valt, in een paar woorden. */
const REASONS: Record<ScopeReason, string> = {
  [ScopeReason.ScopeOtherDir]: 'other folder',
  [ScopeReason.ScopeLockfile]: 'lockfile',
  [ScopeReason.ScopeReformat]: 'only reformatted',
  [ScopeReason.$zero]: 'outside the request',
};

/** Het label van een reden: "lockfile", "only reformatted", "other folder". */
export function scopeReasonLabel(file: ScopeFile): string {

  return REASONS[file.reason] ?? REASONS[ScopeReason.$zero];
}

/**
 * De waarschuwing boven de lijst: "3 files outside the files the request names". Het is een grof
 * vast patroon, geen oordeel: de tekst zegt dat het om de genoemde bestanden gaat.
 */
export function scopeText(files: readonly ScopeFile[]): string {

  return `${plural(files.length, 'file')} outside the files the request names`;
}
