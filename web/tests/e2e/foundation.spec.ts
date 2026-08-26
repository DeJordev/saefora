import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { resolveScenario } from '../support/scenario'

const routes = [
  {
    path: '/',
    language: 'gl',
    presentation: 'Información meteorolóxica para planificar actividades ao aire libre con máis seguridade.',
    available: 'O servizo está dispoñible.',
    unavailable: 'O servizo non está dispoñible neste momento.',
  },
  {
    path: '/es/',
    language: 'es',
    presentation: 'Información meteorológica para planificar actividades al aire libre con mayor seguridad.',
    available: 'El servicio está disponible.',
    unavailable: 'El servicio no está disponible en este momento.',
  },
]

const scenario = resolveScenario(process.env.E2E_SCENARIO)

for (const route of routes) {
  test(`ready: ${route.path} renders its localized available shell accessibly`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const consoleErrors: string[] = []
    const failedRequests: string[] = []
    page.on('console', (message) => {
      if (message.type() === 'error') {
        consoleErrors.push(message.text())
      }
    })
    page.on('requestfailed', (request) => failedRequests.push(request.url()))

    await page.goto(route.path)

    await expect(page.locator('html')).toHaveAttribute('lang', route.language)
    await expect(page.locator('header')).toHaveCount(1)
    await expect(page.locator('main')).toHaveCount(1)
    await expect(page.locator('footer')).toHaveCount(1)
    await expect(page.getByText(route.presentation)).toBeVisible()
    await expect(page.getByText(route.available)).toBeVisible()

    const accessibility = await new AxeBuilder({ page }).analyze()
    const blockingViolations = await evaluateAxeViolations(testInfo, accessibility.violations)
    expect(blockingViolations).toEqual([])
    expect(consoleErrors).toEqual([])
    expect(failedRequests).toEqual([])
  })

  test(`unavailable: ${route.path} renders localized safe feedback without diagnostics`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'unavailable', 'This assertion belongs to the unavailable scenario; the runner asserts it in that pass.')
    const consoleErrors: string[] = []
    const failedRequests: string[] = []
    const unsuccessfulResponses: string[] = []
    page.on('console', (message) => {
      if (message.type() === 'error') {
        consoleErrors.push(message.text())
      }
    })
    page.on('requestfailed', (request) => failedRequests.push(request.url()))
    page.on('response', (response) => {
      if (response.status() >= 400) {
        unsuccessfulResponses.push(`${response.status()} ${response.url()}`)
      }
    })

    await page.goto(route.path)

    await expect(page.locator('html')).toHaveAttribute('lang', route.language)
    await expect(page.getByText(route.presentation)).toBeVisible()
    await expect(page.getByText(route.unavailable)).toBeVisible()
    await expect(page.getByText(route.available)).not.toBeVisible()
    const accessibility = await new AxeBuilder({ page }).analyze()
    const blockingViolations = await evaluateAxeViolations(testInfo, accessibility.violations)
    expect(blockingViolations).toEqual([])
    expect(consoleErrors).toEqual([
      'Failed to load resource: the server responded with a status of 503 (Service Unavailable)',
    ])
    expect(failedRequests).toEqual([])
    expect(unsuccessfulResponses).toEqual([
      `503 ${new URL('/api/v1/health/ready', page.url()).toString()}`,
    ])
  })
}
