import { createHash } from 'node:crypto'
import { writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'

const address = process.env.HTTP_ADDR
const status = Number(process.env.FAKE_API_STATUS)
if (!address || !Number.isInteger(status)) {
  throw new Error('HTTP_ADDR and FAKE_API_STATUS are required for the fake API.')
}

// Rejects a missing or malformed signing key as the API configuration contract
// requires: a canonical padded base64 encoding of exactly 32 bytes.
const signingKey = Buffer.from(process.env.ROUTE_PUBLICATION_TOKEN_KEY ?? '', 'base64')
if (signingKey.length !== 32 || signingKey.toString('base64') !== process.env.ROUTE_PUBLICATION_TOKEN_KEY) {
  throw new Error('ROUTE_PUBLICATION_TOKEN_KEY must be a base64 encoding of exactly 32 bytes.')
}

// Rejects a missing or blank forecast key, which the API will require for point
// consultations. Only presence is checked: the provider defines no format.
const forecastKey = process.env.METEOSIX_API_KEY ?? ''
if (forecastKey.trim() === '') {
  throw new Error('METEOSIX_API_KEY must not be blank.')
}

// Simulates a readiness check that consults its database before answering.
const responseDelayMs = Number(process.env.FAKE_API_DELAY_MS ?? 0)
const [host, port] = address.split(':')
const server = createServer((request, response) => {
  if (request.url === '/api/v1/health/ready') {
    setTimeout(() => {
      response.writeHead(status, { 'content-type': 'application/json' })
      response.end(JSON.stringify({ status: status === 200 ? 'ready' : 'unavailable' }))
    }, responseDelayMs)
    return
  }
  response.writeHead(404).end()
})

if (process.env.FAKE_PID_FILE) {
  await writeFile(process.env.FAKE_PID_FILE, String(process.pid))
}

if (process.env.FAKE_KEY_FINGERPRINT_FILE) {
  await writeFile(process.env.FAKE_KEY_FINGERPRINT_FILE, createHash('sha256').update(signingKey).digest('hex'))
}

if (process.env.FAKE_FORECAST_KEY_FINGERPRINT_FILE) {
  await writeFile(process.env.FAKE_FORECAST_KEY_FINGERPRINT_FILE, createHash('sha256').update(forecastKey).digest('hex'))
}

server.listen(Number(port), host)
process.on('SIGTERM', () => {
  server.closeAllConnections()
  server.close()
  process.exit(0)
})
