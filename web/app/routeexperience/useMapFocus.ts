/**
 * Focus ownership of a removable map canvas and its activation control.
 * Browsers fire no focusout when a focused element is removed, so a canvas
 * descendant that held focus is remembered until focus moves elsewhere. When
 * the map is removed, that focus returns to the control, but never when it
 * has since moved to another element. Call only during component setup.
 */
import { nextTick, type Ref } from 'vue'

/** Focus tracking for the given canvas and the control that reclaims its focus. */
export function useMapFocus(canvas: Readonly<Ref<HTMLElement | undefined>>, control: Readonly<Ref<HTMLElement | undefined>>) {
  let held = false

  /** Handles focusin on the canvas. */
  function entered(): void {
    held = true
  }

  /** Handles focusout on the canvas. */
  function left(event: FocusEvent): void {
    held = event.relatedTarget instanceof Node && canvas.value?.contains(event.relatedTarget) === true
  }

  /** Whether focus is on a canvas descendant, or was until the map removed it. */
  function owns(): boolean {
    const active = document.activeElement
    if (active !== null && active !== document.body) {
      return canvas.value?.contains(active) === true
    }
    return held
  }

  /** Runs `remove`, which removes the map, then returns its focus to the control. */
  async function removing(remove: () => void): Promise<void> {
    const reclaim = owns()
    remove()
    held = false
    if (!reclaim) {
      return
    }
    await nextTick()
    if (document.activeElement === null || document.activeElement === document.body) {
      control.value?.focus()
    }
  }

  return { entered, left, owns, removing }
}
