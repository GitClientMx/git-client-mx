import { Story } from '../../core/wails/backend';

/** De korte hash waarmee een bron in het verhaal staat. */
export function shortHash(hash: string): string {

  return hash.slice(0, 7);
}

/** Het verhaal als platte tekst om te kopiëren: elke zin met zijn commits tussen haakjes erachter. */
export function storyText(story: Story): string {

  return story.sentences.map((sentence) => `${sentence.text} (${sentence.sources.map((source) => shortHash(source.hash)).join(', ')})`).join('\n');
}
