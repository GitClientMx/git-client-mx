import { Story } from '../../core/wails/backend';
import { shortHash } from '../../shared/format';

/** Het verhaal als platte tekst om te kopiëren: elke zin met zijn commits tussen haakjes erachter. */
export function storyText(story: Story): string {

  return story.sentences.map((sentence) => `${sentence.text} (${sentence.sources.map((source) => shortHash(source.hash)).join(', ')})`).join('\n');
}
