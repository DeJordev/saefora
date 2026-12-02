/**
 * Focus ownership of a removable map canvas and its activation control, shared
 * by every site map. Browsers fire no focusout when a focused element is
 * removed, so a canvas descendant that held focus is remembered until focus
 * moves elsewhere. Some browsers instead report focus leaving for no element
 * while the map removes that descendant, just before the failure that must
 * still reclaim it, so such a departure is forgotten only after the current
 * task. When the map is removed, its focus returns to the control, but never
 * when focus has since moved to another element. Call only during component
 * setup.
 */
import { nextTick, type Ref } from 'vue'

/** Focus tracking for the given canvas and the control that reclaims its focus. */
export function useMapFocus(canvas: Readonly<Ref<HTMLElement | undefined>>, control: Readonly<Ref<HTMLElement | undefined>>) {
  let held = false
  // Bumped whenever focus enters or leaves, so a deferred forgetting is dropped once outdated.
  let changes = 0

  /** Handles focusin on the canvas. */
  function entered(): void {
    changes += 1
    held = true
  }

  /** Handles focusout on the canvas; leaving for no element is settled after the current task. */
  function left(event: FocusEvent): void {
    const change = ++changes
    if (event.relatedTarget instanceof Node) {
      held = canvas.value?.contains(event.relatedTarget) === true
      return
    }
    queueMicrotask(() => {
      if (change === changes) {
        held = false
      }
    })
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
