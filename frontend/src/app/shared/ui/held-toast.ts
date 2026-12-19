import { TemplatePortal } from '@angular/cdk/portal';
import { DestroyRef, TemplateRef, ViewContainerRef, effect, inject, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { HeldToast, ToastStore } from '../../core/state/toast-store';

/** Wat een pagina als melding wil laten zien, met de knoppen als template; `null` is geen melding. */
export interface HeldToastSpec extends Omit<HeldToast, 'actions'> {
  /** De knoppen, rechtsonder in de kaart. Ze blijven bij de component die ze declareert. */
  readonly actions?: TemplateRef<unknown> | null;
  /** Wat Dismiss in de statusbalk doet, zoals Close vroeger: het probleem vergeten. */
  readonly onDismiss?: () => void;
  /** Een andere key is een nieuwe melding: de oude gaat weg en de nieuwe komt onderaan, met een eigen klok (`timeout`). */
  readonly key?: string;
}

/** De naam van de pagina waar een melding vandaan komt, uit het eerste deel van de route. */
const PAGES: Record<string, string> = {
  changes: 'Changes',
  history: 'History',
  dossiers: 'Dossiers',
  branches: 'Branches',
  stashes: 'Stashes',
  worktrees: 'Worktrees',
  'lost-found': 'Lost & found',
  compare: 'Compare',
  blame: 'Blame',
  outgoing: 'Outgoing',
  browse: 'Browse files',
  search: 'Search',
  repository: 'Repository',
  groups: 'Repository groups',
  across: 'Across repositories',
  'command-log': 'Command log',
  settings: 'Settings',
};

/** De pagina van een adres: `/history?x=1` is History; de startpagina heeft geen naam. */
export function pageName(url: string): string {

  const first = url.split(/[?#]/)[0].split('/').filter((part) => part !== '')[0] ?? '';

  return PAGES[first] ?? '';
}

/**
 * Houdt een toestand van de component vast als melding rechtsonder (canvas D51), zolang `spec` iets geeft en er een
 * ToastViewport is. Een andere spec werkt de melding bij; `null` of het sluiten van de component laat hem los. Aanroepen in
 * de constructor (injectiecontext). Waar hij vandaan komt is de pagina van dat moment, tenzij de spec een `context` geeft.
 */
export function heldToast(spec: () => HeldToastSpec | null): void {

  const store = inject(ToastStore);
  const router = inject(Router, { optional: true });
  const container = inject(ViewContainerRef);
  const portals = new Map<TemplateRef<unknown>, TemplatePortal>();
  let id: number | null = null;
  let lastKey: string | undefined;
  let dismiss: (() => void) | undefined;

  const portal = (template: TemplateRef<unknown> | null | undefined): TemplatePortal | null => {
    if (template === null || template === undefined) {
      return null;
    }

    let found = portals.get(template);

    if (found === undefined) {
      found = new TemplatePortal(template, container);
      portals.set(template, found);
    }

    return found;
  };

  effect(() => {
    const wanted = store.hosted() ? spec() : null;

    untracked(() => {
      if (wanted === null) {
        if (id !== null) {
          store.release(id);
          id = null;
        }

        return;
      }

      const { actions, onDismiss, key, ...rest } = wanted;
      const message: HeldToast = { ...rest, context: rest.context ?? pageName(router?.url ?? ''), actions: portal(actions) };

      dismiss = onDismiss;

      if (id !== null && key !== lastKey) {
        store.release(id);
        id = null;
      }

      lastKey = key;

      if (id === null) {
        id = store.hold(message, () => dismiss?.());
      } else {
        store.update(id, message);
      }
    });
  });

  inject(DestroyRef).onDestroy(() => {
    if (id !== null) {
      store.release(id);
    }
  });
}
