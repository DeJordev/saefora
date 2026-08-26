type AxeViolation = {
  help: string
  id: string
  impact: string | null | undefined
}

type AttachmentSink = {
  attach(name: string, options: { body: string; contentType: string }): Promise<void>
}

/** Attaches non-blocking Axe findings to the Playwright result for later review. */
export async function reportNonBlockingAxeViolations(attachmentSink: AttachmentSink, violations: AxeViolation[]) {
  const nonBlockingViolations = violations.filter(
    (violation) => violation.impact !== 'serious' && violation.impact !== 'critical',
  )
  if (nonBlockingViolations.length === 0) {
    return
  }

  await attachmentSink.attach('Axe non-blocking violations', {
    body: JSON.stringify(nonBlockingViolations),
    contentType: 'application/json',
  })
}

/** Reports non-blocking Axe findings and returns the violations that must fail the test. */
export async function evaluateAxeViolations(attachmentSink: AttachmentSink, violations: AxeViolation[]) {
  await reportNonBlockingAxeViolations(attachmentSink, violations)
  return violations.filter((violation) => violation.impact === 'serious' || violation.impact === 'critical')
}
