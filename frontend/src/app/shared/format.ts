/**
 * Een aantal met het woord erbij, zoals "1 file" of "3 files". Voor een woord dat niet op "s"
 * eindigt in het meervoud geef je dat als derde: `plural(2, 'stash', 'stashes')`.
 */
export function plural(count: number, word: string, many = `${word}s`): string {

  return `${count} ${count === 1 ? word : many}`;
}

/** De korte vorm van een commit-hash, zoals git hem toont: de eerste zeven tekens. */
export function shortHash(hash: string): string {

  return hash.slice(0, 7);
}

/** Verstreken seconden: "42 s" of "2 min 5 s". */
export function formatSeconds(seconds: number): string {

  return seconds < 60 ? `${seconds} s` : `${Math.floor(seconds / 60)} min ${seconds % 60} s`;
}

/** Hoe lang iets duurt: "42 s" of "1:12". */
export function elapsedText(ms: number): string {

  const seconds = Math.max(0, Math.round(ms / 1000));

  return seconds < 60 ? `${seconds} s` : `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
}

/** "Today" of "Yesterday" voor een dag van nu of gisteren, anders `null`: de aanroeper schrijft de datum op zijn manier. */
export function nearDay(date: Date, now: Date): 'Today' | 'Yesterday' | null {

  const start = (value: Date): number => new Date(value.getFullYear(), value.getMonth(), value.getDate()).getTime();
  const days = Math.round((start(now) - start(date)) / 86_400_000);

  if (days === 0) {
    return 'Today';
  }

  return days === 1 ? 'Yesterday' : null;
}

/** Hoe lang geleden, kort: "just now", "4 min ago", "2 h ago" of "3 days ago". */
export function timeAgo(date: Date, now: Date = new Date()): string {

  const seconds = Math.max(0, Math.round((now.getTime() - date.getTime()) / 1000));

  if (seconds < 60) {
    return 'just now';
  }

  const minutes = Math.floor(seconds / 60);

  if (minutes < 60) {
    return `${minutes} min ago`;
  }

  const hours = Math.floor(minutes / 60);

  if (hours < 24) {
    return `${hours} h ago`;
  }

  return plural(Math.floor(hours / 24), 'day') + ' ago';
}

/** Een opsomming in een zin: "a", "a and b" of "a, b and c". */
export function listText(items: readonly string[]): string {

  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

/** De tekst van het veld waar een `input`- of `change`-event vandaan komt. */
export function inputValue(event: Event): string {

  return (event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value;
}

/** Of het vinkje of keuzerondje waar een `change`-event vandaan komt aan staat. */
export function inputChecked(event: Event): boolean {

  return (event.target as HTMLInputElement).checked;
}

/** Een grootte in bytes zoals mensen hem lezen: "512 KB", "12.5 MB", "1.2 GB". */
export function formatSize(bytes: number): string {

  const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
  let size = bytes;
  let unit = 0;

  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit++;
  }

  if (unit === 0) {
    return plural(bytes, 'byte');
  }

  return `${size >= 100 || Number.isInteger(size) ? Math.round(size) : size.toFixed(1)} ${units[unit]}`;
}

/** De dag als 2026-12-08 (UTC). */
export function isoDay(value: Date | string): string {

  return new Date(value).toISOString().slice(0, 10);
}
