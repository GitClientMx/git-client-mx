import { DOCUMENT, Injectable, effect, inject, signal } from '@angular/core';

/** `system` volgt de instelling van het besturingssysteem. */
export type Theme = 'system' | 'light' | 'dark';

const STORAGE_KEY = 'theme';
const THEMES: readonly Theme[] = ['system', 'light', 'dark'];

/**
 * Het kleurthema. De keuze staat in localStorage: dat is per gebruiker en per machine, en
 * dat is voor een thema precies goed.
 */
@Injectable({ providedIn: 'root' })
export class ThemeService {

  private readonly document = inject(DOCUMENT);
  private readonly themeState = signal<Theme>(readStoredTheme());

  /** Het gekozen thema. */
  readonly theme = this.themeState.asReadonly();

  constructor() {

    effect(() => {
      const theme = this.themeState();
      const root = this.document.documentElement;

      if (theme === 'system') {
        delete root.dataset['theme'];
      } else {
        root.dataset['theme'] = theme;
      }

      storeTheme(theme);
    });
  }

  /** Kiest een thema. */
  set(theme: Theme): void {

    this.themeState.set(theme);
  }

  /** Gaat naar het volgende thema: systeem, licht, donker. */
  cycle(): void {

    this.themeState.update((theme) => THEMES[(THEMES.indexOf(theme) + 1) % THEMES.length]);
  }
}

function readStoredTheme(): Theme {

  try {
    const stored = localStorage.getItem(STORAGE_KEY);

    return THEMES.includes(stored as Theme) ? (stored as Theme) : 'system';
  } catch {
    return 'system';
  }
}

function storeTheme(theme: Theme): void {

  try {
    localStorage.setItem(STORAGE_KEY, theme);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
