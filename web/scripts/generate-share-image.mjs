// Draws public/share-image.png, the image every page shares, from the approved
// mark in public/favicon.svg. It carries no text, so one file serves every
// language. The pinned Chromium makes repeated runs byte-identical; run it with
// `npm run generate:share-image` after changing the mark and commit the result.
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

import { chromium } from '@playwright/test'

const publicFile = (name) => fileURLToPath(new URL(`../public/${name}`, import.meta.url))

const mark = await readFile(publicFile('favicon.svg'), 'utf8')
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, colorScheme: 'light' })
  // #F7F8F6 is the light page background. The square mark stays inside the
  // central 630 px, so services that crop to a square keep it whole.
  await page.setContent(`<style>
    body { margin: 0; height: 100vh; display: grid; place-items: center; background: #F7F8F6; }
    svg { width: 460px; height: 460px; }
  </style>${mark}`)
  await page.screenshot({ path: publicFile('share-image.png') })
} finally {
  await browser.close()
}
