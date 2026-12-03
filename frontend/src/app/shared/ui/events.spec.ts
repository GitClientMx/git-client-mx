import { Dialog } from '@angular/cdk/dialog';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { CopiedFlag } from './copied-flag';
import { CtrlEnter } from './ctrl-enter';
import { Dismiss } from './dismiss';
import { ChangedChecked, InputText } from './field-events';
import { listKeys, tabKey } from './keys';

@Component({
  imports: [Dismiss, InputText, ChangedChecked, CtrlEnter],
  template: `
    <span class="panel" [appDismissWhen]="open()" (appDismiss)="dismissed = dismissed + 1">
      <input class="text" (appInput)="typed = $event" (appCtrlEnter)="sent = sent + 1" />
      <input class="check" type="checkbox" (appChecked)="checked = $event" />
    </span>
  `,
})
class Host {

  readonly open = signal(true);
  dismissed = 0;
  sent = 0;
  typed = '';
  checked = false;
}

@Component({ template: '' })
class Empty {}

describe('Gedeelde event-helpers', () => {

  function render(): { host: Host; element: HTMLElement } {

    const fixture = TestBed.createComponent(Host);

    document.body.appendChild(fixture.nativeElement as HTMLElement);
    fixture.detectChanges();

    return { host: fixture.componentInstance, element: fixture.nativeElement as HTMLElement };
  }

  function escape(): KeyboardEvent {

    const event = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });

    document.body.dispatchEvent(event);

    return event;
  }

  afterEach(() => {
    TestBed.inject(Dialog).closeAll();
    document.body.innerHTML = '';
  });

  it('geeft de waarde van een veld en vinkje, en kent Ctrl+Enter en Cmd+Enter', () => {
    const { host, element } = render();
    const text = element.querySelector<HTMLInputElement>('.text')!;

    text.value = 'abc';
    text.dispatchEvent(new Event('input'));
    element.querySelector<HTMLInputElement>('.check')!.click();
    text.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true }));
    text.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true }));

    expect([host.typed, host.checked, host.sent]).toEqual(['abc', true, 2]);
  });

  it('sluit bij een druk ernaast of Escape, niet bij een druk erin of als er niets open is', () => {
    const { host, element } = render();

    element.querySelector('.text')!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    expect(host.dismissed).toBe(0);

    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    expect(escape().defaultPrevented).toBe(true);
    expect(host.dismissed).toBe(2);

    host.open.set(false);
    TestBed.tick();
    expect(escape().defaultPrevented).toBe(false);
    expect(host.dismissed).toBe(2);
  });

  it('laat Escape aan een dialoog die erboven staat', () => {
    const { host } = render();

    TestBed.inject(Dialog).open(Empty, { disableClose: true });
    escape();

    expect(host.dismissed).toBe(0);
  });

  it('loopt rond in een lijst en laat andere toetsen met rust', () => {
    const moved: number[] = [];
    const keys = { count: 3, active: 0, move: (index: number) => void moved.push(index) };
    const press = (key: string): boolean => listKeys(new KeyboardEvent('keydown', { key }), keys);

    expect([press('ArrowUp'), press('ArrowDown'), press('Escape'), press('a')]).toEqual([true, true, false, false]);
    expect(moved).toEqual([2, 1]);
  });

  it('kiest met pijltjes, Home en End een tabblad; omhoog en omlaag alleen bij een verticale balk', () => {
    const press = (key: string, vertical = false): string | null => {
      const event = new KeyboardEvent('keydown', { key });

      return tabKey(event, ['a', 'b', 'c'], 'a', (id) => id, vertical);
    };

    expect([press('ArrowLeft'), press('ArrowRight'), press('End'), press('ArrowDown'), press('ArrowDown', true)]).toEqual(['c', 'b', 'c', null, 'b']);
  });

  it('haalt "Copied" na de tijd weg, gerekend vanaf de laatste keer', () => {
    vi.useFakeTimers();

    try {
      const flag = TestBed.runInInjectionContext(() => new CopiedFlag<string>(1000));

      flag.show('a');
      vi.advanceTimersByTime(800);
      flag.show('b');
      vi.advanceTimersByTime(800);
      expect(flag.key()).toBe('b');

      vi.advanceTimersByTime(200);
      expect(flag.key()).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});
