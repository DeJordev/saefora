import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, expect, it } from 'vitest'

// Vitest runs from the web package root (vitest.config.ts); Vite would turn a
// CSS import into an empty module.
const tokenSource = readFileSync(resolve('app/styles/tokens.css'), 'utf8')

// Every text-like token is read against every surface it may sit on, in the
// light and dark scheme and again under prefers-contrast: more.
const textTokens = ['color-ink', 'color-ink-muted', 'color-link', 'color-link-visited', 'color-focus', 'color-accent', 'color-state']
const surfaceTokens = ['color-paper', 'color-surface']
const minimumContrast = 7

type Scheme = 'light' | 'dark'
type Palette = Map<string, Record<Scheme, string>>

const [defaultSource, moreContrastSource = ''] = tokenSource.split('@media (prefers-contrast: more)')

function paletteOf(source: string): Palette {
  const palette: Palette = new Map()
  const declaration = /--([\w-]+):\s*light-dark\((#[0-9a-f]{6}),\s*(#[0-9a-f]{6})\)/gi
  for (const [, name, light, dark] of source.matchAll(declaration)) {
    palette.set(name!, { light: light!, dark: dark! })
  }
  return palette
}

function relativeLuminance(hex: string): number {
  const channels = [1, 3, 5].map((start) => Number.parseInt(hex.slice(start, start + 2), 16) / 255)
  const [red, green, blue] = channels.map((value) => (value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4))
  return 0.2126 * red! + 0.7152 * green! + 0.0722 * blue!
}

function contrastRatio(first: string, second: string): number {
  const [lighter, darker] = [relativeLuminance(first), relativeLuminance(second)].sort((a, b) => b - a)
  return (lighter! + 0.05) / (darker! + 0.05)
}

const defaultPalette = paletteOf(defaultSource!)
const morePalette = new Map([...defaultPalette, ...paletteOf(moreContrastSource)])

describe('visual tokens', () => {
  it('declares every text and surface token for both schemes', () => {
    for (const token of [...textTokens, ...surfaceTokens]) {
      expect(defaultPalette.has(token), token).toBe(true)
    }
  })

  it('overrides tokens when more contrast is preferred', () => {
    expect(paletteOf(moreContrastSource).size).toBeGreaterThan(0)
  })

  for (const [preference, palette] of [['default', defaultPalette], ['more contrast', morePalette]] as const) {
    for (const scheme of ['light', 'dark'] as const) {
      it(`keeps text at AAA contrast on every surface (${preference}, ${scheme})`, () => {
        for (const text of textTokens) {
          for (const surface of surfaceTokens) {
            const ratio = contrastRatio(palette.get(text)![scheme], palette.get(surface)![scheme])
            expect(ratio, `${text} on ${surface}: ${ratio.toFixed(2)}`).toBeGreaterThanOrEqual(minimumContrast)
          }
        }
      })
    }
  }
})
