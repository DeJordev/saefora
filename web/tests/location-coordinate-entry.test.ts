import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'

import { useLocationCoordinateEntry } from '../app/locationexperience/useLocationCoordinateEntry'

let wrapper: VueWrapper
let entry: ReturnType<typeof useLocationCoordinateEntry>

beforeEach(() => {
  wrapper = mount(defineComponent({
    setup() {
      entry = useLocationCoordinateEntry()
      return () => h('form', [
        h('input', { id: 'latitude', ref: entry.bindInput('latitude') }),
        h('input', { id: 'longitude', ref: entry.bindInput('longitude') }),
        h('button', { id: 'elsewhere', type: 'button' }),
      ])
    },
  }), { attachTo: document.body })
})

afterEach(() => {
  wrapper.unmount()
})

function focusedId(): string {
  return document.activeElement?.id ?? ''
}

describe('coordinate entry submission', () => {
  it('returns the parsed coordinate and clears earlier errors', () => {
    entry.submit()
    entry.drafts.value = { latitude: '42,8806', longitude: '-8.5457' }

    expect(entry.submit()).toEqual({ latitude: 42.8806, longitude: -8.5457 })
    expect(entry.fieldErrors.value).toEqual({})
    expect(entry.invalidSubmit.value).toBe(false)
  })

  it('reports every invalid field and focuses the first one', () => {
    entry.drafts.value = { latitude: '', longitude: '4e1' }

    expect(entry.submit()).toBeUndefined()
    expect(entry.fieldErrors.value).toEqual({ latitude: 'empty', longitude: 'malformed' })
    expect(entry.invalidSubmit.value).toBe(true)
    expect(focusedId()).toBe('latitude')
  })

  it('focuses the longitude when only it is invalid', () => {
    entry.drafts.value = { latitude: '42,8806', longitude: '181' }

    expect(entry.submit()).toBeUndefined()
    expect(entry.fieldErrors.value).toEqual({ longitude: 'out_of_range' })
    expect(focusedId()).toBe('longitude')
  })

  it('describes a field by its hint and, while invalid, its error', () => {
    entry.drafts.value = { latitude: 'x', longitude: '-8,5457' }
    entry.submit()

    expect(entry.describedBy('latitude')).toBe('location-latitude-hint location-latitude-error')
    expect(entry.describedBy('longitude')).toBe('location-longitude-hint')
  })

  it('withdraws the invalid-submit status without touching field errors', () => {
    entry.submit()

    entry.dismissInvalidSubmit()

    expect(entry.invalidSubmit.value).toBe(false)
    expect(entry.fieldErrors.value).toEqual({ latitude: 'empty', longitude: 'empty' })
  })
})

describe('coordinate entry restoration', () => {
  it('writes plain decimals and clears errors without moving focus', () => {
    entry.submit()
    document.getElementById('elsewhere')!.focus()

    entry.restore({ latitude: 0.0000001, longitude: -8.5457 })

    expect(entry.drafts.value).toEqual({ latitude: '0.0000001', longitude: '-8.5457' })
    expect(entry.fieldErrors.value).toEqual({})
    expect(entry.invalidSubmit.value).toBe(false)
    expect(focusedId()).toBe('elsewhere')
  })

  it('clears drafts and errors when restoring no coordinate', () => {
    entry.drafts.value = { latitude: '42,8806', longitude: 'x' }
    entry.submit()
    document.getElementById('elsewhere')!.focus()

    entry.restore(undefined)

    expect(entry.drafts.value).toEqual({ latitude: '', longitude: '' })
    expect(entry.fieldErrors.value).toEqual({})
    expect(entry.invalidSubmit.value).toBe(false)
    expect(focusedId()).toBe('elsewhere')
  })
})

describe('coordinate entry draft projection', () => {
  it('projects valid drafts written with either decimal separator', () => {
    entry.drafts.value = { latitude: '42,8806', longitude: '-8.5457' }

    expect(entry.draftCoordinate.value).toEqual({ latitude: 42.8806, longitude: -8.5457 })
  })

  it('projects both range extremes on each axis', () => {
    entry.drafts.value = { latitude: '-90', longitude: '180,000' }
    expect(entry.draftCoordinate.value).toEqual({ latitude: -90, longitude: 180 })

    entry.drafts.value = { latitude: '90.0', longitude: '-180' }
    expect(entry.draftCoordinate.value).toEqual({ latitude: 90, longitude: -180 })
  })

  it.each([
    ['empty fields', '', ''],
    ['a partial pair', '42,8806', ''],
    ['an unfinished decimal', '42,', '-8,5457'],
    ['a malformed field', '42,8806', '4e1'],
    ['a latitude beyond its range', '90,000000000000001', '-8,5457'],
    ['a longitude beyond its range', '42,8806', '-180.1'],
  ])('projects nothing for %s', (_case, latitude, longitude) => {
    entry.drafts.value = { latitude, longitude }

    expect(entry.draftCoordinate.value).toBeUndefined()
  })

  it('follows edits and restoration as the fields change', () => {
    entry.drafts.value = { latitude: '42,8806', longitude: '-8,5457' }
    expect(entry.draftCoordinate.value).toEqual({ latitude: 42.8806, longitude: -8.5457 })

    entry.drafts.value = { latitude: '42,8806', longitude: '-8,' }
    expect(entry.draftCoordinate.value).toBeUndefined()

    entry.restore({ latitude: 43.3623, longitude: -8.4115 })
    expect(entry.draftCoordinate.value).toEqual({ latitude: 43.3623, longitude: -8.4115 })

    entry.restore(undefined)
    expect(entry.draftCoordinate.value).toBeUndefined()
  })

  it('reports no errors and moves no focus while invalid drafts are projected', () => {
    document.getElementById('elsewhere')!.focus()

    entry.drafts.value = { latitude: 'x', longitude: '181' }
    expect(entry.draftCoordinate.value).toBeUndefined()

    expect(entry.fieldErrors.value).toEqual({})
    expect(entry.invalidSubmit.value).toBe(false)
    expect(focusedId()).toBe('elsewhere')
  })

  it('keeps earlier submission errors while a valid draft is projected', () => {
    entry.submit()

    entry.drafts.value = { latitude: '42,8806', longitude: '-8,5457' }
    expect(entry.draftCoordinate.value).toEqual({ latitude: 42.8806, longitude: -8.5457 })

    expect(entry.fieldErrors.value).toEqual({ latitude: 'empty', longitude: 'empty' })
    expect(entry.invalidSubmit.value).toBe(true)
  })
})
