/**
 * L2, the real named smoke, in each localized page on a desktop with the
 * keyboard alone: the disclosed search is submitted with Enter, the
 * manifest's explicit non-first NGBE result is chosen and resolved through
 * the real CartoCiudad and NGBE clients behind controlled transports, and
 * the reviewed point is confirmed only from its button. The point is then
 * consulted for 2 hours, the manifest's complete local day is chosen, 4 and
 * 6 hours replace the result and Update refreshes it, all through the actual
 * proxy, API, evaluation and PostgreSQL point cache. The Go owner checks, at
 * each control phase, the name source requests, one cold fill and cache hits
 * afterwards. The map loads on a blank style and is never used.
 */
import { expect, test } from '@playwright/test'

import {
  advanceSmoke,
  chooseDay,
  chooseDuration,
  chooseResult,
  confirmPrepared,
  evaluationPath,
  expectEvaluations,
  expectProvenance,
  expectWindows,
  loadSmokeManifests,
  observeSmokePage,
  refresh,
  resolutionPath,
  searchName,
  searchPath,
  smokeJourney,
  smokeLocales,
} from '../support/location-smoke-page'

const { manifest, control } = loadSmokeManifests()

test.describe('desktop', () => {
  for (const id of ['L2-gl', 'L2-es'] as const) {
    const journey = smokeJourney(manifest, id)
    const search = journey.search!
    const copy = smokeLocales[journey.locale]

    test(`L2 ${journey.locale}: ${copy.path} consults a chosen search result through the real API and database for 2, 4 and 6 hours and updates it from the cache`, async ({ page }) => {
      const observation = await observeSmokePage(page, manifest.origin)
      await page.goto(copy.path)
      await expect(page.locator('html')).toHaveAttribute('lang', journey.locale)
      await advanceSmoke(control, id, { phase: 'begin' })

      await searchName(page, copy, observation, search)
      await chooseResult(page, copy, observation, search, journey.point.selected)
      await confirmPrepared(page, copy)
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
      await advanceSmoke(control, id, { phase: 'finish' })

      expect(observation.posts.map(({ path }) => path)).toEqual([searchPath, resolutionPath, ...Array(4).fill(evaluationPath)])
      expectEvaluations(observation, manifest, journey, [2, 4, 6, 6])
      await expect(page.locator('[data-map-canvas] canvas')).toHaveCount(1)
      expect(observation.unexpected).toEqual([])
      expect(observation.failures).toEqual([])
    })
  }
})
