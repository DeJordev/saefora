// What the guards of a route page release share: the files of one generated
// page, a tolerant directory listing and the failure they raise.
import { readdir } from 'node:fs/promises'

export const PAGE_FILES = ['_payload.json', 'index.html']

export function outputError(message) {
  return new Error(`unexpected route page output: ${message}`)
}

/** Returns the sorted entries of a directory, none when it does not exist. */
export async function filesIn(directory) {
  try {
    return (await readdir(directory)).sort()
  } catch (error) {
    if (error.code === 'ENOENT') {
      return []
    }
    throw error
  }
}
