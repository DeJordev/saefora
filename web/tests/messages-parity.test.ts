import { describe, expect, it } from 'vitest'

import { homeMessages } from '../app/home/messages'
import { locales } from '../app/i18n/locales'
import { territoryMessages } from '../app/routeexperience/territory-messages'
import { messages } from '../app/i18n/messages'
import { mapMessages } from '../app/locationexperience/map-messages'
import { locationMessages } from '../app/locationexperience/messages'
import { resolutionMessages } from '../app/locationexperience/resolution-messages'
import { searchMessages } from '../app/locationexperience/search-messages'
import { observationMessages } from '../app/observationhistory/messages'
import { siteChromeMessages } from '../app/sitechrome/messages'
import { methodologyMessages } from '../app/trustandmethodology/messages'
import { privacyMessages } from '../app/trustandmethodology/privacy-messages'
import { sourceMessages } from '../app/trustandmethodology/source-messages'
import { serviceStatusMessages } from '../app/trustandmethodology/status-messages'
import { uiMessages } from '../app/ui/messages'

const tables = {
  core: messages,
  chrome: siteChromeMessages,
  ui: uiMessages,
  home: homeMessages,
  methodology: methodologyMessages,
  privacy: privacyMessages,
  sources: sourceMessages,
  status: serviceStatusMessages,
  location: locationMessages,
  map: mapMessages,
  search: searchMessages,
  resolution: resolutionMessages,
  observations: observationMessages,
  territory: territoryMessages,
}

/** Credits that are proper names and stay the same in every language. */
const untranslatable = new Set(['© Instituto Geográfico Nacional', 'Xunta de Galicia (Abert@s)'])

type Leaf = { path: string, value: unknown }

function leaves(value: unknown, path = ''): Leaf[] {
  if (typeof value !== 'object' || value === null) return [{ path, value }]
  return Object.entries(value).flatMap(([key, child]) => leaves(child, `${path}/${key}`))
}

/** The key path and the parts of a value that a translation must not change. */
function contract({ path, value }: Leaf): string {
  const fixed = /\/links\/\d+\/reference$/.test(path) ? String(value) : String(value).match(/\{\w+\}/g)?.sort().join('') ?? ''
  return `${path} ${typeof value} ${fixed}`
}

/** Enough words, not counting placeholders, units or symbols, that no two languages share it. */
function isSentence(value: unknown): value is string {
  if (typeof value !== 'string' || untranslatable.has(value)) return false
  return (value.replace(/\{\w+\}/g, '').match(/\p{L}{2,}/gu)?.length ?? 0) >= 4
}

describe.each(Object.entries(tables))('%s messages', (_, table) => {
  const source = leaves(table.gl)
  const sourceSentences = new Set(source.map(({ value }) => value).filter(isSentence))

  it.each(locales)('%s has the Galician keys, placeholders and links', (locale) => {
    expect(leaves(table[locale]).map(contract).sort()).toEqual(source.map(contract).sort())
    expect(leaves(table[locale]).filter(({ value }) => value === '')).toEqual([])
  })

  it.each(['en', 'fr', 'de'] as const)('%s does not stand in with Galician sentences', (locale) => {
    const untranslated = leaves(table[locale]).filter(({ value }) => isSentence(value) && sourceSentences.has(value))
    expect(untranslated).toEqual([])
  })
})
