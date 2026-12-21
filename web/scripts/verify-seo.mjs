// Checks the multilingual SEO conventions of the generic static artifact: head
// metadata and headings of every section page, that no other HTML page escapes
// that check, robots.txt, the section sitemap and the absence of the build
// manifest that would list every prerendered path. Run after `npm run build`.
import { access, readdir, readFile } from 'node:fs/promises'
import { resolve } from 'node:path'

import { duplicateProblems, pageReport, robotsProblems, sitemapProblems, uncheckedPageProblems } from './seo-rules.mjs'
import { SECTION_PATHS } from './sitemap.mjs'

const staticDirectory = resolve('.output/public')

const sections = SECTION_PATHS

// Every section page follows the head conventions. Generated route pages
// are checked by the detail static proof (tests/e2e/route-detail-static.mjs),
// because the generic artifact never contains one.
const checkedSections = Object.keys(sections)

async function exists(path) {
  try {
    await access(path)
    return true
  } catch {
    return false
  }
}

async function readOutput(path) {
  try {
    return await readFile(resolve(staticDirectory, `.${path}`), 'utf8')
  } catch (error) {
    if (error.code === 'ENOENT') {
      throw new Error(`Static output is missing: ${error.path}. Run npm run build first.`)
    }
    throw error
  }
}

async function missingPages(paths) {
  const missing = []
  for (const path of paths) {
    if (!(await exists(resolve(staticDirectory, `.${path}index.html`)))) {
      missing.push(`sitemap: ${path} is not in the artifact`)
    }
  }
  return missing
}

async function htmlFiles() {
  const files = await readdir(staticDirectory, { recursive: true })
  return files.filter((file) => file.endsWith('.html')).sort()
}

async function verifySeo() {
  const reports = []
  for (const section of checkedSections) {
    const paths = sections[section]
    for (const locale of Object.keys(paths)) {
      const document = await readOutput(`${paths[locale]}index.html`)
      reports.push(pageReport(document, { locale, paths, website: section === 'home' }))
    }
  }

  const sitemapPaths = Object.values(sections).flatMap((paths) => Object.values(paths))
  return [
    ...reports.flatMap(({ page, problems }) => problems.map((problem) => `${page} ${problem}`)),
    ...duplicateProblems(reports),
    ...uncheckedPageProblems(await htmlFiles(), sitemapPaths),
    ...sitemapProblems(await readOutput('/sitemap.xml'), sitemapPaths),
    ...await missingPages(sitemapPaths),
    ...robotsProblems(await readOutput('/robots.txt')),
    ...(await exists(resolve(staticDirectory, '_nuxt/builds')) ? ['_nuxt/builds: the app manifest must stay disabled'] : []),
  ]
}

try {
  const problems = await verifySeo()
  if (problems.length > 0) {
    console.error(problems.join('\n'))
    process.exitCode = 1
  }
} catch (error) {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
}
