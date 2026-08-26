import { writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'

const address = process.env.HTTP_ADDR
const status = Number(process.env.FAKE_API_STATUS)
if (!address || !Number.isInteger(status)) {
  throw new Error('HTTP_ADDR and FAKE_API_STATUS are required for the fake API.')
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

server.listen(Number(port), host)
process.on('SIGTERM', () => {
  server.closeAllConnections()
  server.close()
  process.exit(0)
})
