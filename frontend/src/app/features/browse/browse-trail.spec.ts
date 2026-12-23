import { BrowseTrail } from './browse-trail';

const at = (dir: string, path = ''): { dir: string; path: string } => ({ dir, path });

describe('BrowseTrail', () => {
  it('gaat terug en vooruit langs de bezochte plekken', () => {
    const trail = new BrowseTrail();

    trail.visit(at(''), 'r\nc');
    trail.visit(at('src'), 'r\nc');
    trail.visit(at('src', 'src/a.ts'), 'r\nc');

    expect(trail.canGoForward()).toBe(false);
    expect(trail.step(-1)).toEqual(at('src'));
    expect(trail.step(-1)).toEqual(at(''));
    expect(trail.canGoBack()).toBe(false);
    expect(trail.step(-1)).toBeNull();
    expect(trail.step(1)).toEqual(at('src'));
  });

  it('laat de plek staan waar Terug heen ging, en vergeet wat erna kwam bij een nieuwe plek', () => {
    const trail = new BrowseTrail();

    trail.visit(at(''), 'k');
    trail.visit(at('a'), 'k');
    trail.visit(at('b'), 'k');
    trail.step(-1);
    trail.visit(at('a'), 'k');

    expect(trail.canGoForward()).toBe(true);

    trail.visit(at('c'), 'k');

    expect(trail.canGoForward()).toBe(false);
    expect(trail.step(-1)).toEqual(at('a'));
  });

  it('begint opnieuw bij een andere repository of commit', () => {
    const trail = new BrowseTrail();

    trail.visit(at(''), 'een');
    trail.visit(at('a'), 'een');
    trail.visit(at('a'), 'twee');

    expect(trail.canGoBack()).toBe(false);
  });
});
