import { ComponentFixture, TestBed } from '@angular/core/testing';

import { EditorPreference } from '../../core/state/editor-preference';
import { EditorSettings } from './editor-settings';

describe('EditorSettings', () => {
  const fixtures: ComponentFixture<EditorSettings>[] = [];

  afterEach(() => fixtures.splice(0));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(EditorSettings);

    await fixture.whenStable();
    fixture.detectChanges();
    fixtures.push(fixture);

    return fixture.nativeElement as HTMLElement;
  }

  /** Laat de knop zien wat de invoer net deed: het onderdeel is OnPush. */
  async function settle(): Promise<void> {

    await fixtures[0].whenStable();
  }

  it('shows the saved command and saves a change, trimmed', async () => {
    const preference = TestBed.inject(EditorPreference);

    preference.command.set('code');
    const element = await render();
    const input = element.querySelector<HTMLInputElement>('input');
    const save = element.querySelector<HTMLButtonElement>('button');

    expect(input?.value).toBe('code');
    expect(save?.disabled).toBe(true);

    input!.value = '  notepad++  ';
    input!.dispatchEvent(new Event('input'));
    await settle();
    save!.click();

    expect(preference.command()).toBe('notepad++');
  });

  it('clears the command, so the system chooses the program', async () => {
    const preference = TestBed.inject(EditorPreference);

    preference.command.set('code');
    const element = await render();
    const input = element.querySelector<HTMLInputElement>('input')!;

    input.value = '';
    input.dispatchEvent(new Event('input'));
    await settle();
    element.querySelector<HTMLButtonElement>('button')!.click();

    expect(preference.command()).toBe('');
  });
});
