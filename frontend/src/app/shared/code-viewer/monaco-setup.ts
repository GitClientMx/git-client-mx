// Alles van Monaco op één plek. Alleen `MonacoLoader` importeert dit bestand, en dynamisch: zo staat Monaco in een eigen chunk
// die pas geladen wordt als er een bestand opengaat. Alles komt uit het pakket zelf, niets van een CDN.
import * as monaco from 'monaco-editor/editor/editor.api';

// De API alleen is een kale editor; folding is een losse bijdrage. Andere (zoeken, hover, contextmenu) horen er niet bij:
// zoeken doet het veld in de kop, en het menu is van de app.
import 'monaco-editor/editor/contrib/folding/browser/folding';

// De kleuring per taal. Elke registratie is klein; de grammatica zelf laadt pas als een bestand in die taal opengaat.
// Houd deze lijst gelijk aan de talen in `languages.ts`.
import 'monaco-editor/languages/definitions/bat/register';
import 'monaco-editor/languages/definitions/cpp/register';
import 'monaco-editor/languages/definitions/csharp/register';
import 'monaco-editor/languages/definitions/css/register';
import 'monaco-editor/languages/definitions/dart/register';
import 'monaco-editor/languages/definitions/dockerfile/register';
import 'monaco-editor/languages/definitions/go/register';
import 'monaco-editor/languages/definitions/graphql/register';
import 'monaco-editor/languages/definitions/hcl/register';
import 'monaco-editor/languages/definitions/html/register';
import 'monaco-editor/languages/definitions/ini/register';
import 'monaco-editor/languages/definitions/java/register';
import 'monaco-editor/languages/definitions/javascript/register';
import 'monaco-editor/languages/definitions/kotlin/register';
import 'monaco-editor/languages/definitions/less/register';
import 'monaco-editor/languages/definitions/lua/register';
import 'monaco-editor/languages/definitions/markdown/register';
import 'monaco-editor/languages/definitions/perl/register';
import 'monaco-editor/languages/definitions/php/register';
import 'monaco-editor/languages/definitions/powershell/register';
import 'monaco-editor/languages/definitions/protobuf/register';
import 'monaco-editor/languages/definitions/python/register';
import 'monaco-editor/languages/definitions/r/register';
import 'monaco-editor/languages/definitions/ruby/register';
import 'monaco-editor/languages/definitions/rust/register';
import 'monaco-editor/languages/definitions/scala/register';
import 'monaco-editor/languages/definitions/scss/register';
import 'monaco-editor/languages/definitions/shell/register';
import 'monaco-editor/languages/definitions/sql/register';
import 'monaco-editor/languages/definitions/swift/register';
import 'monaco-editor/languages/definitions/typescript/register';
import 'monaco-editor/languages/definitions/xml/register';
import 'monaco-editor/languages/definitions/yaml/register';

import { cssDefaults, lessDefaults, scssDefaults } from 'monaco-editor/languages/features/css/register';
import 'monaco-editor/languages/features/html/register';
import { jsonDefaults } from 'monaco-editor/languages/features/json/register';
import { javascriptDefaults, typescriptDefaults } from 'monaco-editor/languages/features/typescript/register';

// Je leest een bestand uit een commit, los van de rest van het project: elke import zou "niet gevonden" zijn. Geen rode
// strepen dus. Uit in de mode en niet met de validatie-opties: die kijkt Monaco pas na het ophalen van de worker, en voor
// TypeScript is dat 7 MB voor niets.
for (const defaults of [cssDefaults, scssDefaults, lessDefaults, jsonDefaults, typescriptDefaults, javascriptDefaults]) {
  defaults.setModeConfiguration({ ...defaults.modeConfiguration, diagnostics: false });
}

// Per soort een eigen worker. De `new URL` staat voluit bij elke aanroep: alleen zo herkent de builder hem en bundelt hij
// de worker als apart bestand van de app zelf. Daarom is er in de CSP ook geen `blob:` nodig.
self.MonacoEnvironment = {
  getWorker: (_workerId: string, label: string): Worker => {

    switch (label) {
      case 'json':
        return new Worker(new URL('./json.worker', import.meta.url), { type: 'module' });
      case 'css':
      case 'scss':
      case 'less':
        return new Worker(new URL('./css.worker', import.meta.url), { type: 'module' });
      case 'html':
      case 'handlebars':
      case 'razor':
        return new Worker(new URL('./html.worker', import.meta.url), { type: 'module' });
      case 'typescript':
      case 'javascript':
        return new Worker(new URL('./ts.worker', import.meta.url), { type: 'module' });
      default:
        return new Worker(new URL('./editor.worker', import.meta.url), { type: 'module' });
    }
  },
};

export { monaco };
