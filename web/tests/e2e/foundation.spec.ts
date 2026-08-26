import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

const routes = [
  {
    path: '/',
    language: 'gl',
    presentation: 'Información meteorolóxica para planificar actividades ao aire libre con máis seguridade.',
    available: 'O servizo está dispoñible.',
  },
  {
    path: '/es/',
    language: 'es',
    presentation: 'Información meteorológica para planificar actividades al aire libre con mayor seguridad.',
    available: 'El servicio está disponible.',
  },
]

for (const route of routes) {
  test(`ready: ${route.path} renders its localized available shell accessibly`, async ({ page }) => {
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
    const blockingViolations = accessibility.violations.filter(
      (violation) => violation.impact === 'serious' || violation.impact === 'critical',
    )
    expect(blockingViolations).toEqual([])
    expect(consoleErrors).toEqual([])
    expect(failedRequests).toEqual([])
  })
}
