/**
 * Een aantal met het woord erbij, zoals "1 file" of "3 files". Voor een woord dat niet op "s"
 * eindigt in het meervoud geef je dat als derde: `plural(2, 'stash', 'stashes')`.
 */
export function plural(count: number, word: string, many = `${word}s`): string {

  return `${count} ${count === 1 ? word : many}`;
}

/** Een opsomming in een zin: "a", "a and b" of "a, b and c". */
export function listText(items: readonly string[]): string {

  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

/** De tekst van het veld waar een `input`- of `change`-event vandaan komt. */
export function inputValue(event: Event): string {

  return (event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value;
}
