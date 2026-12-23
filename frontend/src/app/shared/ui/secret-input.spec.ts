import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { SecretInput } from './secret-input';

@Component({
  imports: [SecretInput],
  template: `<input appSecret class="eigen" />`,
})
class Host {}

describe('SecretInput', () => {

  it('verbergt het veld en laat de browser het niet invullen of nakijken', () => {

    const fixture = TestBed.createComponent(Host);

    fixture.detectChanges();

    const input = (fixture.nativeElement as HTMLElement).querySelector('input') as HTMLInputElement;

    expect(input.type).toBe('password');
    expect(input.getAttribute('autocomplete')).toBe('off');
    expect(input.getAttribute('spellcheck')).toBe('false');
    expect(input.getAttribute('autocapitalize')).toBe('off');
    expect(input.classList).toContain('eigen');
  });
});
