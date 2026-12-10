/**
 * L1, the real coordinate smoke, in each localized page on a desktop with
 * the keyboard alone: a typed off-grid point is consulted for 2 hours, the
 * manifest's complete local day is chosen, 4 and 6 hours replace the result
 * and Update refreshes it, all through the actual proxy, API, evaluation and
 * PostgreSQL point cache. The Go owner checks, at each control phase, one
 * cold fill and cache hits afterwards. In the journey that proves the
 * failure, the owner then drops the cell's owned generation and fails its
 * numeric source, so a second Update is an actual miss: the real temporary
 * answer keeps the previous result, and Retry, once the source is restored,
 * refills it. Expected windows, categories and
 * provenance come from the owner's independent manifest; the map loads on a
 * blank style and is never used.
 */
import { expect, test } from '@playwright/test'

import {
  advanceSmoke,
  chooseDay,
  chooseDuration,
  confirmCoordinate,
  expectEvaluations,
  expectProvenance,
  expectWindows,
  loadSmokeManifests,
  observeSmokePage,
  refresh,
  refreshFails,
  retryRefill,
  smokeJourney,
  smokeLocales,
} from '../support/location-smoke-page'

const { manifest, control } = loadSmokeManifests()

test.describe('desktop', () => {
  for (const id of ['L1-gl', 'L1-es'] as const) {
    const journey = smokeJourney(manifest, id)
    const copy = smokeLocales[journey.locale]

    test(`L1 ${journey.locale}: ${copy.path} consults a typed coordinate through the real API and database for 2, 4 and 6 hours and updates it from the cache`, async ({ page }) => {
      const observation = await observeSmokePage(page, manifest.origin)
      await page.goto(copy.path)
      await expect(page.locator('html')).toHaveAttribute('lang', journey.locale)
      await advanceSmoke(control, id, { phase: 'begin' })

      await confirmCoordinate(page, copy, journey.point.selected)
      await advanceSmoke(control, id, { phase: 'checkpoint', stage: 'cold' })
      await chooseDay(page, copy, journey.locale, manifest.day)
      await expectWindows(page, copy, manifest.windows[2])
      await expectProvenance(page, copy, manifest, journey)

      for (const hours of [4, 6] as const) {
        await chooseDuration(page, copy, hours, manifest.day)
        await expectWindows(page, copy, manifest.windows[hours])
        await expectProvenance(page, copy, manifest, journey)
      }
      await advanceSmoke(control, id, { phase: 'checkpoint', stage: 'durations' })

      await refresh(page, copy, 6)
      await expectWindows(page, copy, manifest.windows[6])
      await expectProvenance(page, copy, manifest, journey)
      await advanceSmoke(control, id, { phase: 'checkpoint', stage: 'refresh' })

      if (journey.refreshFailure) {
        await advanceSmoke(control, id, { phase: 'arm' })
        await refreshFails(page, copy, 6, manifest.day)
        await expectWindows(page, copy, manifest.windows[6])
        await expectProvenance(page, copy, manifest, journey)
        await advanceSmoke(control, id, { phase: 'recover' })
        await retryRefill(page, copy, 6, manifest.day)
        await expectWindows(page, copy, manifest.windows[6])
        await expectProvenance(page, copy, manifest, journey)
      }
      await advanceSmoke(control, id, { phase: 'finish' })

      if (journey.refreshFailure) {
        expectEvaluations(observation, manifest, journey, [2, 4, 6, 6, 6, 6], { temporaryFailureAt: 4 })
      } else {
        expectEvaluations(observation, manifest, journey, [2, 4, 6, 6])
      }
      await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
      expect(observation.unexpected).toEqual([])
      expect(observation.failures).toEqual([])
    })
  }
})
