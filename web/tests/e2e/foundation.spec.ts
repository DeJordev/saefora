import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

import { evaluateAxeViolations } from '../support/accessibility'
import { type BrowserConsoleError, unexpectedConsoleErrors } from '../support/console'
import { type BrowserHTTPResponse, unexpectedHTTPResponses } from '../support/network'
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

const readinessPath = '/api/v1/health/ready'
const scenario = resolveScenario(process.env.E2E_SCENARIO)

for (const route of routes) {
  test(`ready: ${route.path} renders its localized available shell accessibly`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'ready', 'This assertion belongs to the ready scenario; the runner asserts it in that pass.')
    const consoleErrors: BrowserConsoleError[] = []
    const failedRequests: string[] = []
    const unsuccessfulResponses: BrowserHTTPResponse[] = []
    page.on('console', (message) => {
      if (message.type() === 'error') {
        consoleErrors.push({ text: message.text(), url: message.location().url })
      }
    })
    page.on('requestfailed', (request) => failedRequests.push(request.url()))
    page.on('response', (response) => {
      if (response.status() >= 400) {
        unsuccessfulResponses.push({ status: response.status(), url: response.url() })
      }
    })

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
    expect(unexpectedConsoleErrors(consoleErrors)).toEqual([])
    expect(failedRequests).toEqual([])
    expect(unexpectedHTTPResponses(unsuccessfulResponses)).toEqual([])
  })

  test(`unavailable: ${route.path} renders localized safe feedback without diagnostics`, async ({ page }, testInfo) => {
    test.skip(scenario !== 'unavailable', 'This assertion belongs to the unavailable scenario; the runner asserts it in that pass.')
    const consoleErrors: BrowserConsoleError[] = []
    const failedRequests: string[] = []
    const unsuccessfulResponses: BrowserHTTPResponse[] = []
    page.on('console', (message) => {
      if (message.type() === 'error') {
        consoleErrors.push({ text: message.text(), url: message.location().url })
      }
    })
    page.on('requestfailed', (request) => failedRequests.push(request.url()))
    page.on('response', (response) => {
      if (response.status() >= 400) {
        unsuccessfulResponses.push({ status: response.status(), url: response.url() })
      }
    })

    await page.goto(route.path)

    await expect(page.locator('html')).toHaveAttribute('lang', route.language)
    await expect(page.getByText(route.presentation)).toBeVisible()
    await expect(page.getByText(route.unavailable)).toBeVisible()
    await expect(page.getByText(route.available)).not.toBeVisible()
    const accessibility = await new AxeBuilder({ page }).analyze()
    const blockingViolations = await evaluateAxeViolations(testInfo, accessibility.violations)
    // The readiness `503` is contractual in this scenario, so it is tolerated by
    // the resource it came from and still proven exactly by the response below.
    const readinessURL = new URL(readinessPath, page.url()).toString()
    const contractualReadinessResponse = { status: 503, url: readinessURL }
    expect(blockingViolations).toEqual([])
    expect(unexpectedConsoleErrors(consoleErrors, readinessURL)).toEqual([])
    expect(failedRequests).toEqual([])
    expect(unsuccessfulResponses).toEqual([contractualReadinessResponse])
    expect(unexpectedHTTPResponses(unsuccessfulResponses, [contractualReadinessResponse])).toEqual([])
  })
}
