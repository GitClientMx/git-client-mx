/**
 * Hulp voor tests van de pagina Worktrees: een keuze in een menu (Checks, ⋯, Continue in Claude Code)
 * en een bord rond de agents openen.
 */

/** Een keuze in het open menu, op zijn label (de eerste regel, zonder uitleg of stand). */
export function menuItem(label: string): Promise<HTMLButtonElement> {

  return vi.waitFor(() => {
    const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((item) => {
      const first = item.querySelector('span');

      return (first?.firstElementChild ?? first)?.textContent?.trim() === label;
    });

    expect(found).toBeDefined();

    return found as HTMLButtonElement;
  });
}

/** Opent een menu met de knop met deze tekst of dit aria-label, en geeft de keuze daarin. */
export async function fromMenu(root: HTMLElement, trigger: string, label: string): Promise<HTMLButtonElement> {

  const find = (): HTMLButtonElement | null =>
    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === trigger) ??
    root.querySelector<HTMLButtonElement>(`button[aria-label="${trigger}"]`);

  await vi.waitFor(() => expect(find()).not.toBeNull());
  find()?.click();

  return menuItem(label);
}

/** De knop Checks in de kop; zijn tekst hangt af van wat er aan staat. */
export function checksButton(root: HTMLElement): HTMLButtonElement | null {

  return root.querySelector<HTMLButtonElement>('.head button[title^="What the merge queue checks"]');
}

/** Opent het menu Checks en geeft de keuze daarin. */
export async function fromChecks(root: HTMLElement, label: string): Promise<HTMLButtonElement> {

  await vi.waitFor(() => expect(checksButton(root)).not.toBeNull());
  checksButton(root)?.click();

  return menuItem(label);
}

/** Opent een bord rond de agents, zoals Merge queue of Lessons. */
export async function openBoard(root: HTMLElement, name: string): Promise<void> {

  const find = (): HTMLButtonElement | undefined =>
    [...root.querySelectorAll<HTMLButtonElement>('.boards__item')].find((item) => item.querySelector('.boards__name')?.textContent?.trim() === name);

  await vi.waitFor(() => expect(find()).toBeDefined());
  find()?.click();
}
