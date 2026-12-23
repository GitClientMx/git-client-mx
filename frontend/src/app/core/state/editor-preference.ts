import { Injectable } from '@angular/core';

import { storedText } from '../../shared/storage';

const KEY = 'editor-command';

/**
 * De editor waarin "Open in editor" een bestand opent, onthouden per gebruiker op deze machine: een commandoregel zoals
 * `code` of `"C:\Program Files\Notepad++\notepad++.exe"`. Leeg is het programma dat het systeem voor het bestandstype kent.
 */
@Injectable({ providedIn: 'root' })
export class EditorPreference {

  readonly command = storedText(KEY);
}
