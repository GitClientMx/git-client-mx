import { ComponentFixture, TestBed } from '@angular/core/testing';

import { DIFF_TOOL_PRESETS, DiffToolPreference } from '../../core/state/diff-tool-preference';
import { DiffToolSettings } from './diff-tool-settings';

describe('DiffToolSettings', () => {
  let fixture: ComponentFixture<DiffToolSettings>;

  beforeEach(() => localStorage.clear());

  async function render(): Promise<HTMLElement> {

    fixture = TestBed.createComponent(DiffToolSettings);

    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  it('offers the presets and no command while no tool is chosen', async () => {
    const element = await render();
    const options = [...element.querySelectorAll('option')].map((option) => option.textContent?.trim());

    expect(options).toEqual(['None', 'Beyond Compare', 'KDiff3', 'Meld', 'WinMerge', 'VS Code', 'Other program…']);
    expect(TestBed.inject(DiffToolPreference).diffCommand()).toBe('');
    expect(TestBed.inject(DiffToolPreference).mergeCommand()).toBe('');
  });

  it('gives the commands of the chosen preset', async () => {
    const element = await render();
    const select = element.querySelector('select')!;

    select.value = 'vscode';
    select.dispatchEvent(new Event('change'));
    await fixture.whenStable();

    const preference = TestBed.inject(DiffToolPreference);

    expect(preference.diffCommand()).toBe('code --wait --diff {local} {remote}');
    expect(preference.mergeCommand()).toBe('code --wait --merge {remote} {local} {base} {merged}');
    expect(element.textContent).toContain('code --wait --diff');
  });

  it('takes the own commands of another program, trimmed', async () => {
    const element = await render();
    const select = element.querySelector('select')!;

    select.value = 'custom';
    select.dispatchEvent(new Event('change'));
    await fixture.whenStable();
    fixture.detectChanges();

    const [diff, merge] = [...element.querySelectorAll<HTMLInputElement>('input')];

    diff.value = '  mytool {local} {remote}  ';
    diff.dispatchEvent(new Event('input'));
    merge.value = 'mytool {base} {merged}';
    merge.dispatchEvent(new Event('input'));

    const preference = TestBed.inject(DiffToolPreference);

    expect(preference.diffCommand()).toBe('mytool {local} {remote}');
    expect(preference.mergeCommand()).toBe('mytool {base} {merged}');
  });

  it('has a diff command with {local} and {remote} and a merge command with {merged} in every preset', () => {
    for (const preset of DIFF_TOOL_PRESETS) {
      expect(preset.diff).toContain('{local}');
      expect(preset.diff).toContain('{remote}');
      expect(preset.merge).toContain('{merged}');
    }
  });
});
