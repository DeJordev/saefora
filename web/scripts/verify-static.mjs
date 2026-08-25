import { readFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import { resolve } from 'node:path'

const staticDirectory = resolve('.output/public')
const rootDocument = resolve(staticDirectory, 'index.html')
const verificationTimeoutMs = 5_000

async function listen(server) {
  await new Promise((resolveListen, rejectListen) => {
    server.once('error', rejectListen)
    server.listen(0, '127.0.0.1', () => {
      server.off('error', rejectListen)
      resolveListen()
    })
  })
}

async function close(server) {
  await new Promise((resolveClose, rejectClose) => {
    server.close((error) => {
      if (error) {
        rejectClose(error)
        return
      }
      resolveClose()
    })
  })
}

async function verifyStaticArtifact() {
  let document
  try {
    document = await readFile(rootDocument)
  } catch (error) {
    if (error.code === 'ENOENT') {
      throw new Error(`Static output is missing: ${rootDocument}. Run npm run build first.`)
    }
    throw error
  }

  const server = createServer((request, response) => {
    if (request.method !== 'GET' || request.url !== '/') {
      response.writeHead(404).end()
      return
    }

    response.writeHead(200, { 'content-type': 'text/html; charset=utf-8' })
    response.end(document)
  })

  try {
    await listen(server)
    const address = server.address()
    if (!address || typeof address === 'string') {
      throw new Error('Static verification server did not bind to a TCP address.')
    }

    const response = await fetch(`http://127.0.0.1:${address.port}/`, {
      signal: AbortSignal.timeout(verificationTimeoutMs),
    })
    if (!response.ok) {
      throw new Error(`Static root request failed with HTTP ${response.status}.`)
    }

    const body = await response.text()
    if (!body.includes('Sae Fora')) {
      throw new Error('Static root response does not contain "Sae Fora".')
    }
  } finally {
    if (server.listening) {
      await close(server)
    }
  }
}

try {
  await verifyStaticArtifact()
} catch (error) {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
}
