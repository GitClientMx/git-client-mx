import { AppError } from '../wails/app-error';
import { Resource } from './resource';

describe('Resource', () => {

  it('bewaart de waarde, en wist een oude fout zodra laden weer lukt', async () => {

    const resource = new Resource<number[]>([]);

    await resource.load(() => Promise.reject(new AppError('unknown', 'nee')));
    expect(resource.error()?.code).toBe('unknown');

    await resource.load(() => Promise.resolve([1]));
    expect(resource.value()).toEqual([1]);
    expect(resource.error()).toBeNull();
    expect(resource.loading()).toBe(false);
  });

  it('houdt bij een fout de oude waarde, tenzij clearOnError', async () => {

    const keeps = new Resource('');
    const clears = new Resource('', { clearOnError: true });

    for (const resource of [keeps, clears]) {
      await resource.load(() => Promise.resolve('a'));
      await resource.load(() => Promise.reject(new Error('nee')));
    }

    expect(keeps.value()).toBe('a');
    expect(clears.value()).toBe('');
  });

  it('negeert een antwoord dat na reset of een nieuwer verzoek komt', async () => {

    const resource = new Resource('');
    let answer: (value: string) => void = () => undefined;
    const slow = resource.load(() => new Promise((resolve) => (answer = resolve)));

    expect(resource.loading()).toBe(true);
    resource.reset();
    answer('te laat');
    await slow;

    expect(resource.value()).toBe('');
    expect(resource.loading()).toBe(false);
  });
});
