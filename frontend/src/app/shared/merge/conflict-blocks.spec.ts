import { blockAt, parseConflicts, resolveBlock } from './conflict-blocks';

const ZDIFF3 = 'een\n<<<<<<< main\ntwee van main\n||||||| basis\ntwee\n=======\nTWEE van feature\n>>>>>>> feature\ndrie\n';

describe('parseConflicts', () => {
  it('vindt ons, basis en hun, met posities', () => {
    const [block, ...rest] = parseConflicts(ZDIFF3);

    expect(rest).toEqual([]);
    expect(block.line).toBe(2);
    expect(ZDIFF3.slice(block.from, block.to)).toBe('<<<<<<< main\ntwee van main\n||||||| basis\ntwee\n=======\nTWEE van feature\n>>>>>>> feature\n');
    expect(block.ours.text).toBe('twee van main\n');
    expect(block.base?.text).toBe('twee\n');
    expect(block.theirs.text).toBe('TWEE van feature\n');
    expect(block.markers.map((m) => ZDIFF3.slice(m.from, m.to))).toEqual(['<<<<<<< main', '||||||| basis', '=======', '>>>>>>> feature']);
  });

  it('kan ook zonder basis, met lege kanten en meerdere blokken', () => {
    const text = '<<<<<<< a\n=======\nx\n>>>>>>> b\nmidden\n<<<<<<<\ny\n=======\n>>>>>>>';
    const blocks = parseConflicts(text);

    expect(blocks).toHaveLength(2);
    expect(blocks[0]).toMatchObject({ line: 1, base: null, ours: { text: '' }, theirs: { text: 'x\n' } });
    expect(blocks[1]).toMatchObject({ line: 6, ours: { text: 'y\n' }, theirs: { text: '' }, to: text.length });
  });

  it('negeert wat op een markering lijkt maar geen blok vormt', () => {
    expect(parseConflicts('a\n=======\nb\n>>>>>>> x\n')).toEqual([]);
    expect(parseConflicts('<<<<<<< a\nx\n======= niet alleen\ny\n>>>>>>> b\n')).toEqual([]);
    expect(parseConflicts('<<<<<<<< acht\nx\n=======\ny\n>>>>>>> b\n')).toEqual([]);
  });

  it('begint opnieuw bij een tweede begin-markering', () => {
    const blocks = parseConflicts('<<<<<<< kapot\nx\n<<<<<<< a\ny\n=======\nz\n>>>>>>> b\n');

    expect(blocks).toHaveLength(1);
    expect(blocks[0]).toMatchObject({ line: 3, ours: { text: 'y\n' } });
  });

  it('accepteert CRLF', () => {
    const blocks = parseConflicts('<<<<<<< a\r\nx\r\n=======\r\ny\r\n>>>>>>> b\r\n');

    expect(blocks[0].theirs.text).toBe('y\r\n');
  });
});

describe('resolveBlock', () => {
  const [block] = parseConflicts(ZDIFF3);

  it('geeft de tekst per keuze', () => {
    expect(resolveBlock(block, 'ours')).toBe('twee van main\n');
    expect(resolveBlock(block, 'theirs')).toBe('TWEE van feature\n');
    expect(resolveBlock(block, 'base')).toBe('twee\n');
    expect(resolveBlock(block, 'ours-theirs')).toBe('twee van main\nTWEE van feature\n');
    expect(resolveBlock(block, 'theirs-ours')).toBe('TWEE van feature\ntwee van main\n');
  });

  it('maakt van de tekst met een keuze een opgelost bestand', () => {
    const text = ZDIFF3.slice(0, block.from) + resolveBlock(block, 'theirs') + ZDIFF3.slice(block.to);

    expect(text).toBe('een\nTWEE van feature\ndrie\n');
    expect(parseConflicts(text)).toEqual([]);
  });
});

describe('blockAt', () => {
  const blocks = parseConflicts('a\n<<<<<<<\nx\n=======\ny\n>>>>>>>\nb\n<<<<<<<\nx\n=======\ny\n>>>>>>>\n');

  it('geeft het blok onder de cursor, of het volgende', () => {
    expect(blockAt(blocks, 0)).toBe(0);
    expect(blockAt(blocks, blocks[0].from + 3)).toBe(0);
    expect(blockAt(blocks, blocks[0].to)).toBe(1);
    expect(blockAt(blocks, blocks[1].to + 5)).toBe(-1);
  });
});
