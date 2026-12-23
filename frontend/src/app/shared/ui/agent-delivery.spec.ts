import { Clipboard } from '@angular/cdk/clipboard';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TerminalStore } from '../../core/state/terminal-store';
import { createFakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { AppError } from '../../core/wails/app-error';
import { FeedbackDelivery } from '../../core/wails/backend';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { AgentDelivery } from './agent-delivery';

describe('AgentDelivery', () => {
  const copied: string[] = [];
  const texts = { sent: 'verstuurd', what: 'the task', copied: 'gekopieerd', refused: 'niet aangenomen' };

  beforeEach(() => {
    copied.length = 0;
    TestBed.configureTestingModule({
      providers: [provideFakeBackend(createFakeBackend()), { provide: Clipboard, useValue: { copy: (text: string) => copied.push(text) > 0 } }],
    });
  });

  it('kiest de terminal en meldt dat het verstuurd is', () => {
    const select = vi.spyOn(TestBed.inject(TerminalStore), 'select').mockImplementation(() => undefined);

    expect(TestBed.inject(AgentDelivery).deliver({ sent: true, terminal: 't1', prompt: 'p' }, texts)).toBe(true);
    expect(select).toHaveBeenCalledWith('t1');
    expect(lastSuccessText()).toContain('verstuurd');
    expect(copied).toEqual([]);
  });

  it('zet de opdracht op het klembord, met de tekst die bij de terminal past', () => {
    vi.spyOn(TestBed.inject(TerminalStore), 'select').mockImplementation(() => undefined);
    const delivery = TestBed.inject(AgentDelivery);

    expect(delivery.deliver({ sent: false, terminal: '', prompt: 'een' }, texts)).toBe(false);
    expect(lastSuccessText()).toContain('gekopieerd');

    delivery.deliver({ sent: false, terminal: 't1', prompt: 'twee' }, texts);
    expect(lastSuccessText()).toContain('niet aangenomen');
    expect(copied).toEqual(['een', 'twee']);
  });

  it('send: staat op busy zolang Go de opdracht maakt, en zegt waar hij heen ging', async () => {
    vi.spyOn(TestBed.inject(TerminalStore), 'select').mockImplementation(() => undefined);
    const delivery = TestBed.inject(AgentDelivery);
    const busy = signal(false);
    let answer: (value: FeedbackDelivery) => void = () => undefined;
    const sending = delivery.send(() => new Promise((resolve) => (answer = resolve)), texts, { busy });

    expect(busy()).toBe(true);
    answer({ sent: true, terminal: 't1', prompt: 'p' });

    expect(await sending).toBe('sent');
    expect(busy()).toBe(false);
    expect(lastSuccessText()).toContain('verstuurd');

    expect(await delivery.send(() => Promise.resolve({ sent: false, terminal: '', prompt: 'p' }), texts)).toBe('copied');
    expect(copied).toEqual(['p']);
  });

  it('send: meldt een fout als toast, of waar de aanroeper wil, en geeft failed', async () => {
    const delivery = TestBed.inject(AgentDelivery);
    const busy = signal(false);
    const fail = (): Promise<FeedbackDelivery> => Promise.reject(new AppError('unknown', 'stuk'));

    expect(await delivery.send(fail, texts, { busy })).toBe('failed');
    expect(busy()).toBe(false);
    expect(lastErrorText()).toContain('stuk');

    const onError = vi.fn();

    expect(await delivery.send(fail, texts, { onError })).toBe('failed');
    expect(onError).toHaveBeenCalledWith(expect.objectContaining({ code: 'unknown' }));
  });
});
