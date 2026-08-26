import { describe, expect, it, vi } from 'vitest'

import { evaluateAxeViolations, reportNonBlockingAxeViolations } from './accessibility'

describe('reportNonBlockingAxeViolations', () => {
  it('attaches lower-severity Axe findings without including blocking findings', async () => {
    const attach = vi.fn().mockResolvedValue(undefined)

    await reportNonBlockingAxeViolations(
      { attach },
      [
        { id: 'color-contrast', impact: 'moderate', help: 'Contrast needs attention' },
        { id: 'landmark-one-main', impact: 'serious', help: 'Main landmark is missing' },
      ],
    )

    expect(attach).toHaveBeenCalledWith('Axe non-blocking violations', {
      body: JSON.stringify([{ id: 'color-contrast', impact: 'moderate', help: 'Contrast needs attention' }]),
      contentType: 'application/json',
    })
  })

  it('does not attach an empty report', async () => {
    const attach = vi.fn().mockResolvedValue(undefined)

    await reportNonBlockingAxeViolations({ attach }, [{ id: 'document-title', impact: 'critical', help: 'Title missing' }])

    expect(attach).not.toHaveBeenCalled()
  })
})

describe('evaluateAxeViolations', () => {
  it('reports non-blocking findings and returns only blocking violations', async () => {
    const attach = vi.fn().mockResolvedValue(undefined)
    const violations = [
      { id: 'color-contrast', impact: 'moderate', help: 'Contrast needs attention' },
      { id: 'landmark-one-main', impact: 'serious', help: 'Main landmark is missing' },
      { id: 'document-title', impact: 'critical', help: 'Title missing' },
    ]

    await expect(evaluateAxeViolations({ attach }, violations)).resolves.toEqual([
      { id: 'landmark-one-main', impact: 'serious', help: 'Main landmark is missing' },
      { id: 'document-title', impact: 'critical', help: 'Title missing' },
    ])
    expect(attach).toHaveBeenCalledTimes(1)
  })
})
