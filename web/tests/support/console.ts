/** A browser console error, identified by the resource that reported it. */
export type BrowserConsoleError = {
  text: string
  url: string
}

/**
 * Returns the console errors a scenario must fail on.
 *
 * The unavailable scenario provokes one contractual readiness `503`, which
 * Chromium reports as a failed resource load. Tolerating it by resource keeps
 * the assertion tied to the application request rather than to Chromium's
 * message wording, which carries no contract and changes between versions.
 */
export function unexpectedConsoleErrors(
  errors: readonly BrowserConsoleError[],
  toleratedResourceURL?: string,
): BrowserConsoleError[] {
  return errors.filter((error) => error.url !== toleratedResourceURL)
}
