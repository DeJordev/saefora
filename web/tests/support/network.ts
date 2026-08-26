/** An unsuccessful browser response identified by its status and resource URL. */
export type BrowserHTTPResponse = {
  status: number
  url: string
}

/** Returns unsuccessful responses not explicitly allowed by the current scenario. */
export function unexpectedHTTPResponses(
  responses: readonly BrowserHTTPResponse[],
  allowedResponses: readonly BrowserHTTPResponse[] = [],
): BrowserHTTPResponse[] {
  return responses.filter(
    (response) => !allowedResponses.some((allowed) => allowed.status === response.status && allowed.url === response.url),
  )
}
