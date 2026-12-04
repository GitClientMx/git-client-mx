import { DOCUMENT, Injectable, inject } from '@angular/core';
import type * as Monaco from 'monaco-editor/editor/editor.api';

import { withoutEmbeddedFonts } from './stylesheet';

/** De API van Monaco, zoals `MonacoLoader` hem geeft. */
export type MonacoApi = typeof Monaco;

/** De bundel met de stijlen van Monaco: `styles` in angular.json, zonder hem in index.html te zetten. */
const STYLESHEET = 'monaco.css';

/**
 * De dunne laag die Monaco laadt, pas als iemand erom vraagt: de code en de stijlen. De specs vervangen hem door een
 * nep-versie: jsdom kan Monaco niet draaien.
 */
@Injectable({ providedIn: 'root' })
export class MonacoLoader {

  private readonly document = inject(DOCUMENT);
  private loading: Promise<MonacoApi> | null = null;

  /** Monaco, geladen bij de eerste vraag; een mislukte poging wordt de volgende keer opnieuw gedaan. */
  load(): Promise<MonacoApi> {

    this.loading ??= Promise.all([import('./monaco-setup'), this.addStylesheet()]).then(
      ([setup]) => setup.monaco,
      (error: unknown) => {
        this.loading = null;

        throw error;
      },
    );

    return this.loading;
  }

  /**
   * Eerst de stijlen erin: Monaco meet bij het maken van een editor de letters en de regels. Opgehaald en als `<style>` gezet in
   * plaats van met een `<link>`, om het ingebedde font eruit te halen. De overgebleven paden gelden vanaf de root van de app.
   */
  private async addStylesheet(): Promise<void> {

    const response = await fetch(STYLESHEET);

    if (!response.ok) {
      throw new Error(`${STYLESHEET} could not be loaded: ${response.status}`);
    }

    const style = this.document.createElement('style');

    style.textContent = withoutEmbeddedFonts(await response.text());
    this.document.head.append(style);
  }
}
