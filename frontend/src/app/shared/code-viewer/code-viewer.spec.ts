import { Clipboard } from '@angular/cdk/clipboard';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { createFakeMonaco, FakeEditor, FakeMonaco, provideFakeMonaco } from '../../testing/fake-monaco';
import { menuItem } from '../../testing/worktrees-page';
import { CodeViewer } from './code-viewer';
import { MATCH_CLASS, matchDecorations } from './decorations';
import { languageForPath } from './languages';
import { MonacoLoader } from './monaco-loader';
import { withoutEmbeddedFonts } from './stylesheet';
import { hexColor, viewerTheme } from './theme';

describe('languageForPath', () => {
  it('kiest de taal naar de extensie, ook met hoofdletters', () => {
    expect(['a/main.go', 'x.TS', 'x.tsx', 'x.mjs', 'x.json', 'x.scss', 'x.vue', 'x.h', 'x.yml', 'x.md', 'x.toml'].map(languageForPath)).toEqual([
      'go', 'typescript', 'typescript', 'javascript', 'json', 'scss', 'html', 'cpp', 'yaml', 'markdown', 'ini',
    ]);
  });

  it('kent een bestand dat zijn taal in de naam draagt', () => {
    expect(['docker/Dockerfile', 'Makefile', '.gitignore'].map(languageForPath)).toEqual(['dockerfile', 'shell', 'shell']);
  });

  it('maakt van wat hij niet kent plaintext', () => {
    expect(['x.onbekend', 'LICENSE', 'map.go/zonder', '.env.local', 'constructor', 'x.constructor'].map(languageForPath)).toEqual(Array(6).fill('plaintext'));
  });
});

describe('matchDecorations', () => {
  it('maakt van de regels vanaf 0 hele regels vanaf 1, in de volgorde van het bestand', () => {
    const decorations = matchDecorations(new Set([4, 0]));

    expect(decorations.map((decoration) => decoration.range.startLineNumber)).toEqual([1, 5]);
    expect(decorations[0].options).toEqual({ isWholeLine: true, className: MATCH_CLASS, marginClassName: MATCH_CLASS });
    expect(matchDecorations(new Set())).toEqual([]);
  });
});

describe('withoutEmbeddedFonts', () => {
  it('haalt alleen een font uit een data:-URL weg', () => {
    const file = '@font-face{font-family:codicon;src:url("./media/codicon.ttf")}';
    const image = '.a{background:url(data:image/png;base64,AAAA)}';

    expect(withoutEmbeddedFonts(`@font-face{font-family:codicon;src:url(data:font/ttf;base64,AAEA) format("truetype")}${image}${file}`)).toBe(image + file);
    expect(withoutEmbeddedFonts("@font-face {\n  src: url('data:font/ttf;base64,AA');\n}")).toBe('');
  });
});

describe('viewerTheme', () => {
  const tokens: Record<string, string> = { '--color-bg': ' #fff', '--color-text': '#1f2328', '--color-accent': '#2f6fde', '--color-syntax-keyword': '#cf222e' };

  it('neemt de kleuren uit de CSS-tokens, en slaat over wat ontbreekt', () => {
    const theme = viewerTheme((name) => tokens[name] ?? '', false);

    expect(theme.base).toBe('vs');
    expect(theme.colors['editor.background']).toBe('#ffffff');
    expect(theme.colors['editor.selectionBackground']).toBe('#2f6fde40');
    expect(theme.colors['editorLineNumber.foreground']).toBeUndefined();
    expect(theme.rules).toContainEqual({ token: 'keyword', foreground: 'cf222e', fontStyle: 'bold' });
    expect(theme.rules.some((rule) => rule.token === 'comment')).toBe(false);
    expect(viewerTheme(() => '', true).base).toBe('vs-dark');
  });

  it('schrijft een korte kleur uit', () => {
    expect([hexColor('#abc'), hexColor('#ABCD'), hexColor('#a1b2c3d4'), hexColor('red'), hexColor('')]).toEqual(['#aabbcc', '#AABBCCDD', '#a1b2c3d4', null, null]);
  });
});

describe('CodeViewer', () => {
  let monaco: FakeMonaco;
  let fixture: ComponentFixture<CodeViewer>;

  beforeEach(() => {
    monaco = createFakeMonaco();
  });

  afterEach(() => {
    delete document.documentElement.dataset['theme'];
  });

  async function show(text: string, path: string): Promise<FakeEditor> {

    TestBed.configureTestingModule({ providers: [provideFakeMonaco(monaco)] });
    fixture = TestBed.createComponent(CodeViewer);
    fixture.componentRef.setInput('text', text);
    fixture.componentRef.setInput('path', path);
    await vi.waitFor(() => expect(monaco.editors[0]?.model?.value).toBe(text));

    return monaco.editors[0];
  }

  it('maakt een alleen-lezen editor met een naam voor schermlezers, waar Tab weer uit gaat', async () => {
    const editor = await show('package main\n', 'src/main.go');

    expect(editor.model?.language).toBe('go');
    expect(editor.options).toMatchObject({
      readOnly: true,
      tabFocusMode: true,
      automaticLayout: true,
      folding: true,
      wordWrap: 'off',
      minimap: { enabled: false },
      lineNumbers: 'on',
      ariaLabel: 'Contents of src/main.go',
    });
  });

  it('vervangt bij een ander bestand alleen het model, en ruimt het oude op', async () => {
    const editor = await show('een\n', 'a.txt');

    fixture.componentRef.setInput('text', 'twee\n');
    fixture.componentRef.setInput('path', 'b.json');
    await vi.waitFor(() => expect(editor.model?.value).toBe('twee\n'));

    expect(monaco.editors).toHaveLength(1);
    expect(monaco.models.map((model) => [model.language, model.disposed])).toEqual([['plaintext', true], ['json', false]]);
    expect(editor.options['ariaLabel']).toBe('Contents of b.json');
  });

  it('markeert de gevonden regels, ook na een wissel, en brengt de eerste in beeld', async () => {
    const editor = await show('a\nb\nc\n', 'a.txt');

    fixture.componentRef.setInput('found', new Set([2, 1]));
    await vi.waitFor(() => expect(editor.decorations).toEqual(matchDecorations(new Set([1, 2]))));
    expect(editor.revealed).toEqual([2]);

    fixture.componentRef.setInput('text', 'x\ny\nz\n');
    await vi.waitFor(() => expect(editor.model?.value).toBe('x\ny\nz\n'));
    await vi.waitFor(() => expect(editor.decorations).toHaveLength(2));

    fixture.componentRef.setInput('found', new Set());
    await vi.waitFor(() => expect(editor.decorations).toEqual([]));
  });

  it('geeft de regel waarop geklikt is', async () => {
    const editor = await show('a\nb\n', 'a.txt');
    const clicked: number[] = [];

    fixture.componentInstance.lineClick.subscribe((line) => clicked.push(line));
    editor.click(2);

    expect(clicked).toEqual([2]);
  });

  it('kopieert de selectie met een eigen menu bij een rechtsklik', async () => {
    const editor = await show('regel een\n', 'a.txt');
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const rightClick = (): void => {

      (fixture.nativeElement as HTMLElement).querySelector('.code-viewer__box')?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
    };

    editor.selected = 'regel';
    rightClick();
    (await menuItem('Copy')).click();

    expect(copy).toHaveBeenCalledWith('regel');
  });

  it('houdt het menu open als de rechterknop pas daarna losgelaten wordt, zoals op Linux en macOS', async () => {
    await show('regel\n', 'a.txt');
    const box = (fixture.nativeElement as HTMLElement).querySelector('.code-viewer__box') as HTMLElement;

    box.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2 }));
    box.dispatchEvent(new MouseEvent('auxclick', { bubbles: true, button: 2 }));
    await fixture.whenStable();

    expect(document.querySelector('.code-viewer__menu')).not.toBeNull();
  });

  it('wisselt van thema met de app mee', async () => {
    document.documentElement.dataset['theme'] = 'light';
    await show('a\n', 'a.txt');

    expect(monaco.theme).toBe('app-light');
    expect(monaco.themes.get('app-light')?.base).toBe('vs');

    document.documentElement.dataset['theme'] = 'dark';
    await vi.waitFor(() => expect(monaco.theme).toBe('app-dark'));
    expect(monaco.themes.get('app-dark')?.base).toBe('vs-dark');
  });

  it('ruimt de editor en het model op als hij verdwijnt', async () => {
    const editor = await show('a\n', 'a.txt');

    fixture.destroy();

    expect(editor.disposed).toBe(true);
    expect(monaco.models.every((model) => model.disposed)).toBe(true);
  });

  it('zegt het als Monaco niet geladen kan worden', async () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined);

    TestBed.configureTestingModule({ providers: [{ provide: MonacoLoader, useValue: { load: () => Promise.reject(new Error('weg')) } }] });
    fixture = TestBed.createComponent(CodeViewer);
    fixture.componentRef.setInput('text', 'a');
    fixture.componentRef.setInput('path', 'a.txt');

    await vi.waitFor(() => expect((fixture.nativeElement as HTMLElement).textContent).toContain('could not be loaded'));
    expect(error).toHaveBeenCalled();
    error.mockRestore();
  });
});
