import type { GetReadinessResponse } from '../generated/types.gen'

// @ts-expect-error The generated readiness response permits only status: 'ready'.
export const invalidHealthResponse: GetReadinessResponse = { status: 'unavailable' }
