import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';

import { TerminalStore } from '../../core/state/terminal-store';
import { createFakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { lastSuccessText } from '../../testing/toasts';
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
});
