/**
 * Returns the DOM address to `/` with empty history state after every test.
 * The location page writes its selection into the URL fragment, which a later
 * test would otherwise open as a link. Node-environment suites have no history.
 */
import { afterEach } from 'vitest'

afterEach(() => {
  if (typeof history !== 'undefined') {
    history.replaceState(null, '', '/')
  }
})
