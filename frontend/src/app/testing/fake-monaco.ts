import { Provider } from '@angular/core';
import type * as Monaco from 'monaco-editor/editor/editor.api';

import { MonacoApi, MonacoLoader } from '../shared/code-viewer/monaco-loader';

/** Een model van de nep-Monaco. */
export interface FakeModel {
  value: string;
  language: string;
  uri: string;
  disposed: boolean;
  getValue: () => string;
  onDidChangeContent: (listener: () => void) => void;
  /** Speelt na dat de gebruiker de tekst wijzigt. */
  type: (value: string) => void;
  getValueInRange: () => string;
  getFullModelRange: () => Monaco.IRange;
  dispose: () => void;
}

/** Een editor van de nep-Monaco: wat het component erin zette, om na te kijken. */
export interface FakeEditor {
  options: Record<string, unknown>;
  model: FakeModel | null;
  decorations: Monaco.editor.IModelDeltaDecoration[];
  revealed: number[];
  selected: string;
  disposed: boolean;
  /** Speelt een klik met de linkerknop na op een regel (vanaf 1). */
  click: (line: number) => void;
}

/** Wat de nep-Monaco bijhoudt. */
export interface FakeMonaco {
  editors: FakeEditor[];
  models: FakeModel[];
  /** De naam van het thema dat nu geldt, en de gedefinieerde thema's. */
  theme: string;
  themes: Map<string, Monaco.editor.IStandaloneThemeData>;
  api: MonacoApi;
}

const RANGE: Monaco.IRange = { startLineNumber: 1, startColumn: 1, endLineNumber: 1, endColumn: 1 };

/**
 * Een Monaco zonder beeld, voor jsdom. Hij kent alleen wat `CodeViewer` gebruikt, en houdt bij wat daarmee gebeurt. De
 * tekst van het open model staat ook in het element (`.fake-monaco`), zodat een spec ziet wat er in beeld zou staan.
 */
export function createFakeMonaco(): FakeMonaco {

  const fake: FakeMonaco = { editors: [], models: [], theme: '', themes: new Map(), api: undefined as unknown as MonacoApi };

  const createModel = (value: string, language: string, uri: { path: string }): FakeModel => {

    let changed: () => void = () => undefined;
    const model: FakeModel = {
      getValue: () => model.value,
      onDidChangeContent: (listener) => {
        changed = listener;
      },
      type: (next) => {
        model.value = next;
        changed();
      },
      value,
      language,
      uri: uri.path,
      disposed: false,
      getValueInRange: () => fake.editors.find((editor) => editor.model === model)?.selected ?? '',
      getFullModelRange: () => RANGE,
      dispose: () => {
        model.disposed = true;
      },
    };

    fake.models.push(model);

    return model;
  };

  const create = (element: HTMLElement, options: Record<string, unknown>): unknown => {

    const view = element.ownerDocument.createElement('div');
    let mouseDown: (event: unknown) => void = () => undefined;
    const editor: FakeEditor = {
      options: { ...options },
      model: null,
      decorations: [],
      revealed: [],
      selected: '',
      disposed: false,
      click: (line) => mouseDown({ event: { leftButton: true }, target: { position: { lineNumber: line } } }),
    };

    view.className = 'fake-monaco';
    view.tabIndex = 0;
    element.append(view);
    fake.editors.push(editor);

    return {
      setModel: (model: FakeModel) => {
        editor.model = model;
        // Zoals Monaco: markeringen horen bij het model.
        editor.decorations = [];
        view.textContent = model.value;
      },
      getModel: () => editor.model,
      saveViewState: () => null,
      restoreViewState: () => undefined,
      getSelection: () => RANGE,
      setSelection: () => {
        editor.selected = editor.model?.value ?? '';
      },
      focus: () => view.focus(),
      updateOptions: (changed: Record<string, unknown>) => {
        Object.assign(editor.options, changed);
        view.setAttribute('aria-label', String(editor.options['ariaLabel']));
      },
      createDecorationsCollection: () => ({
        set: (decorations: Monaco.editor.IModelDeltaDecoration[]) => {
          editor.decorations = decorations;
        },
      }),
      revealLineInCenterIfOutsideViewport: (line: number) => editor.revealed.push(line),
      onMouseDown: (listener: (event: unknown) => void) => {
        mouseDown = listener;
      },
      dispose: () => {
        editor.disposed = true;
        view.remove();
      },
    };
  };

  fake.api = {
    Uri: { from: (parts: { path: string }) => parts },
    editor: {
      create,
      createModel,
      defineTheme: (name: string, theme: Monaco.editor.IStandaloneThemeData) => fake.themes.set(name, theme),
      setTheme: (name: string) => {
        fake.theme = name;
      },
    },
  } as unknown as MonacoApi;

  return fake;
}

/** Vervangt het laden van Monaco door de nep-versie. */
export function provideFakeMonaco(fake: FakeMonaco): Provider {

  return { provide: MonacoLoader, useValue: { load: () => Promise.resolve(fake.api) } };
}
