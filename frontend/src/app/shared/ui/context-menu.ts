/**
 * Opent het menu van een `cdkContextMenuTriggerFor` op de plek van een rechtsklik die elders viel; `anchor` is het element
 * met die trigger.
 *
 * Niet met `trigger.open()`: op Linux en macOS komt `contextmenu` al bij het indrukken van de knop, en de `auxclick` van het
 * loslaten valt dan buiten het menu en sluit het meteen. De CDK slaat die alleen over als de trigger zelf de rechtsklik
 * krijgt, dus die krijgt hij hier. Zonder bubbelen: de luisteraars hogerop hebben de rechtsklik al gezien.
 */
export function openContextMenu(anchor: HTMLElement, event: MouseEvent): void {

  const { clientX, clientY, button, ctrlKey } = event;

  anchor.dispatchEvent(new MouseEvent('contextmenu', { cancelable: true, clientX, clientY, button, ctrlKey }));
}
