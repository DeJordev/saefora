// Guards of the territory pages of a route page release.
import { readdir, readFile } from 'node:fs/promises'
import { join, relative } from 'node:path'

import { TERRITORY_PATHS, territoryPages, territoryPath, territoryTree, territoryView } from '../app/routeexperience/territory.ts'

import { filesIn, outputError, PAGE_FILES } from './route-output.mjs'

// The territory pages the publications call for, in every locale, each with
// the routes it must link (the index links provinces instead).
export function territoryListings(publications, localeSpaces) {
  const tree = territoryTree(publications.map(({ route }) => route))
  return territoryPages(tree).flatMap((segments) => localeSpaces.map(({ locale, catalogue }) => ({
    path: territoryPath(locale, segments),
    links: territoryView(tree, segments).routes.map(({ id }) => `${catalogue}${id}/`),
  })))
}

// Exactly those pages exist, each linking its routes.
export async function assertTerritoryPages(publicDirectory, territories) {
  const expected = new Set(territories.flatMap(({ path }) => PAGE_FILES.map((file) => join(publicDirectory, path, file))))
  for (const index of Object.values(TERRITORY_PATHS)) {
    const directory = join(publicDirectory, index)
    const entries = await readdir(directory, { recursive: true, withFileTypes: true }).catch((error) => {
      if (error.code === 'ENOENT') {
        return []
      }
      throw error
    })
    const stray = entries.filter((entry) => entry.isFile()).map((entry) => join(entry.parentPath, entry.name))
      .find((file) => !expected.has(file))
    if (stray !== undefined) {
      throw outputError(`unlisted territory page ${relative(publicDirectory, stray)}`)
    }
  }
  for (const { path, links } of territories) {
    const files = await filesIn(join(publicDirectory, path))
    if (PAGE_FILES.some((file) => !files.includes(file))) {
      throw outputError(`missing territory page ${path}`)
    }
    const page = await readFile(join(publicDirectory, path, 'index.html'), 'utf8')
    const missing = links.find((link) => !page.includes(`href="${link}"`))
    if (missing !== undefined) {
      throw outputError(`${path} does not link route ${missing}`)
    }
  }
}
