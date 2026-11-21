import { Injectable, effect, signal } from '@angular/core';

const KEY = 'editor-command';

/**
 * De editor waarin "Open in editor" een bestand opent, onthouden per gebruiker op deze machine: een commandoregel zoals
 * `code` of `"C:\Program Files\Notepad++\notepad++.exe"`. Leeg is het programma dat het systeem voor het bestandstype kent.
 */
@Injectable({ providedIn: 'root' })
export class EditorPreference {

  readonly command = signal(read());

  constructor() {

    effect(() => write(this.command()));
  }
}

function read(): string {

  try {
    return localStorage.getItem(KEY) ?? '';
  } catch {
    return '';
  }
}

function write(value: string): void {

  try {
    localStorage.setItem(KEY, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
