import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, expect, it } from 'vitest'

// Vitest runs from the web package root (vitest.config.ts); Vite would turn a
// CSS import into an empty module.
const tokenSource = readFileSync(resolve('app/styles/tokens.css'), 'utf8')

const surfaceTokens = ['color-paper', 'color-surface', 'color-surface-subtle']
const secondaryTextTokens = [
  'color-ink-muted',
  'color-link',
  'color-link-visited',
  'color-focus',
  'color-accent',
  'color-state',
  'color-primary',
  'color-secondary',
]
const evaluationStates = ['favorable', 'mixed', 'unfavorable', 'incomplete'] as const

const contrastAAA = 7
const contrastAA = 4.5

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
  it('declares every required surface, text, action and evaluation token in both schemes', () => {
    const required = [
      'color-ink',
      'color-on-primary',
      ...surfaceTokens,
      ...secondaryTextTokens,
      ...evaluationStates.flatMap((state) => [`color-eval-${state}-fg`, `color-eval-${state}-bg`]),
    ]
    for (const token of required) {
      expect(defaultPalette.has(token), token).toBe(true)
    }
  })

  it('overrides tokens when more contrast is preferred', () => {
    expect(paletteOf(moreContrastSource).size).toBeGreaterThan(0)
  })

  for (const scheme of ['light', 'dark'] as const) {
    it(`keeps primary ink at AAA contrast on every surface (${scheme})`, () => {
      for (const surface of surfaceTokens) {
        const ratio = contrastRatio(defaultPalette.get('color-ink')![scheme], defaultPalette.get(surface)![scheme])
        expect(ratio, `color-ink on ${surface}: ${ratio.toFixed(2)}`).toBeGreaterThanOrEqual(contrastAAA)
      }
    })

    it(`keeps secondary, accent and primary action pairs at AA contrast or above (${scheme})`, () => {
      for (const text of secondaryTextTokens) {
        for (const surface of surfaceTokens) {
          const ratio = contrastRatio(defaultPalette.get(text)![scheme], defaultPalette.get(surface)![scheme])
          expect(ratio, `${text} on ${surface}: ${ratio.toFixed(2)}`).toBeGreaterThanOrEqual(contrastAA)
        }
      }

      const ctaRatio = contrastRatio(defaultPalette.get('color-on-primary')![scheme], defaultPalette.get('color-primary')![scheme])
      expect(ctaRatio, `color-on-primary on color-primary: ${ctaRatio.toFixed(2)}`).toBeGreaterThanOrEqual(contrastAA)
    })

    it(`keeps every semantic evaluation badge at AA contrast on its chip and on surface (${scheme})`, () => {
      for (const state of evaluationStates) {
        const fg = defaultPalette.get(`color-eval-${state}-fg`)![scheme]
        const bg = defaultPalette.get(`color-eval-${state}-bg`)![scheme]
        const surface = defaultPalette.get('color-surface')![scheme]
        expect(contrastRatio(fg, bg), `${state} fg on chip bg`).toBeGreaterThanOrEqual(contrastAA)
        expect(contrastRatio(fg, surface), `${state} fg on surface`).toBeGreaterThanOrEqual(contrastAA)
      }
    })

    it(`keeps all text and evaluation tokens at AAA contrast under prefers-contrast: more (${scheme})`, () => {
      for (const text of ['color-ink', ...secondaryTextTokens]) {
        for (const surface of surfaceTokens) {
          const ratio = contrastRatio(morePalette.get(text)![scheme], morePalette.get(surface)![scheme])
          expect(ratio, `more-contrast ${text} on ${surface}: ${ratio.toFixed(2)}`).toBeGreaterThanOrEqual(contrastAAA)
        }
      }
      for (const state of evaluationStates) {
        const fg = morePalette.get(`color-eval-${state}-fg`)![scheme]
        const bg = morePalette.get(`color-eval-${state}-bg`)![scheme]
        expect(contrastRatio(fg, bg), `more-contrast ${state} fg on bg`).toBeGreaterThanOrEqual(contrastAAA)
      }
      const moreCtaRatio = contrastRatio(
        morePalette.get('color-on-primary')![scheme],
        morePalette.get('color-primary')![scheme],
      )
      expect(moreCtaRatio, `more-contrast color-on-primary on color-primary`).toBeGreaterThanOrEqual(contrastAAA)
    })
  }
})
