<script setup lang="ts">
/**
 * The optional map of the confirmed consultation point over the configured
 * IGN style, shown only after an explicit request. With a `prepare` listener
 * it also lets visitors prepare a point on it.
 *
 * Before activation, including in generated HTML, the block discloses the
 * direct connection to IGN servers and loads nothing; later point changes do
 * not activate it. The control stays mounted and keeps focus through loading
 * and success, where it is aria-disabled so one session runs at a time; after
 * a failure the same control retries with a new session at the latest point.
 * Loading, ready and failure share one polite status line. A missing style
 * fails without contacting anything. There is no automatic retry.
 *
 * While a session runs it follows the `point` prop, which must be the
 * confirmed coordinate, never a draft. Another style returns to explicit
 * activation; unmounting disposes the session. When a failure or replacement
 * removes a map descendant that held focus, focus returns to the control
 * (useMapFocus), also when the browser reports that focus leaving during the
 * removal, and never when it has since moved elsewhere. The marker is
 * decorative: the HTML consultation states the point. The IGN credit is HTML
 * outside the map.
 *
 * Only with a `prepare` listener, a click or tap on the ready map emits the
 * admitted coordinate and politely announces it, never moving focus; it
 * confirms nothing. The `draft` prop, a syntactically valid coordinate, then
 * shows a distinct decorative marker without moving the camera or activating
 * the map, and the HTML explains preparation and both markers by shape.
 * Without a listener, the map neither recognises clicks nor shows the draft.
 */
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { MapPin } from 'lucide-vue-next'

import type { Coordinate } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { loadMapLibrary } from '../cartography/map-library'
import { useMapFocus } from '../cartography/useMapFocus'
import { openLocationMap, type LocationMapLibraryPort, type LocationMapSession } from './location-map'
import { IGN_LINKS, mapMessages } from './map-messages'

const props = withDefaults(defineProps<{
  locale: Locale
  /** The confirmed consultation coordinate, if any. */
  point?: Coordinate
  /** The valid draft coordinate of the entry fields, if any; shown only while preparing. */
  draft?: Coordinate
  /** Deployment-configured cartographic style; absent or empty fails safely. */
  styleUrl?: string
  /** The map library import; replaceable so tests need no browser renderer. */
  loadLibrary?: () => Promise<LocationMapLibraryPort>
  /**
   * The `prepare` event, declared as a prop so the map prepares points only
   * when a listener exists: receives a coordinate prepared on the ready map.
   */
  onPrepare?: (point: Coordinate) => void
}>(), { point: undefined, draft: undefined, styleUrl: undefined, loadLibrary: loadMapLibrary, onPrepare: undefined })

type MapState = 'idle' | 'loading' | 'ready' | 'failed'

const headingId = useId()
const text = computed(() => mapMessages[props.locale])
const state = ref<MapState>('idle')
const busy = computed(() => state.value === 'loading' || state.value === 'ready')
const preparing = computed(() => props.onPrepare !== undefined)
// On a ready map, a preparation replaces the readiness message; 'clearing'
// empties the line for one tick so an identical announcement is spoken again.
const announcement = ref<'clearing' | 'prepared'>()
const statusMessage = computed(() => {
  if (state.value === 'idle') {
    return ''
  }
  if (state.value === 'ready' && announcement.value !== undefined) {
    return announcement.value === 'prepared' ? text.value.prepared : ''
  }
  return text.value[state.value]
})
const control = ref<HTMLButtonElement>()
const canvas = ref<HTMLDivElement>()
let session: LocationMapSession | undefined
const mapFocus = useMapFocus(canvas, control)

function close(next: MapState): Promise<void> {
  return mapFocus.removing(() => {
    session?.dispose()
    session = undefined
    announcement.value = undefined
    state.value = next
  })
}

function markerElement(role: 'confirmed' | 'draft'): HTMLElement {
  const marker = document.createElement('span')
  marker.className = role === 'draft' ? 'location-map-marker location-map-marker--draft' : 'location-map-marker'
  marker.dataset.markerRole = role
  marker.setAttribute('aria-hidden', 'true')
  return marker
}

async function prepare(point: Coordinate): Promise<void> {
  announcement.value = 'clearing'
  props.onPrepare?.(point)
  await nextTick()
  if (announcement.value === 'clearing') {
    announcement.value = 'prepared'
  }
}

async function activate(): Promise<void> {
  if (busy.value) {
    return
  }
  if (!props.styleUrl) {
    state.value = 'failed'
    return
  }
  state.value = 'loading'
  await nextTick()
  if (state.value !== 'loading' || canvas.value === undefined) {
    return
  }
  session = openLocationMap(
    {
      container: canvas.value,
      styleUrl: props.styleUrl,
      uiStrings: { ...text.value.controls },
      markerElement: markerElement('confirmed'),
      point: props.point,
      ...(preparing.value ? { draftMarkerElement: markerElement('draft'), draft: props.draft } : {}),
    },
    {
      ready: () => (state.value = 'ready'),
      failed: () => void close('failed'),
      ...(preparing.value ? { prepared: (point: Coordinate) => void prepare(point) } : {}),
    },
    props.loadLibrary,
  )
}

watch(() => props.point, (point) => {
  announcement.value = undefined
  session?.update(point)
})
watch(() => props.draft, (draft) => session?.updateDraft(draft))
watch(() => props.styleUrl, () => void close('idle'))
onBeforeUnmount(() => session?.dispose())
</script>

<template>
  <section
    data-location-map
    class="location-map space-y-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
    :aria-labelledby="headingId"
  >
    <h2
      :id="headingId"
      class="m-0 font-heading text-lg font-semibold text-ink"
    >
      {{ text.title }}
    </h2>
    <p class="m-0 text-sm text-ink-muted">
      {{ text.notice }}
    </p>
    <template v-if="preparing">
      <p class="m-0 text-xs text-ink-muted">
        {{ text.preparation }}
      </p>
      <ul
        data-map-legend
        class="location-map-legend m-0 flex list-none flex-wrap gap-x-5 gap-y-2 p-0 text-xs text-ink-muted"
      >
        <li class="flex items-center gap-2">
          <span
            class="location-map-marker"
            aria-hidden="true"
          />
          {{ text.legend.confirmed }}
        </li>
        <li class="flex items-center gap-2">
          <span
            class="location-map-marker location-map-marker--draft"
            aria-hidden="true"
          />
          {{ text.legend.draft }}
        </li>
      </ul>
    </template>
    <p
      v-else
      class="m-0 text-xs text-ink-muted"
    >
      {{ text.marker }}
    </p>
    <button
      ref="control"
      data-map-control
      type="button"
      :aria-disabled="busy ? 'true' : undefined"
      class="inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
      @click="activate"
    >
      <MapPin
        class="size-4 shrink-0"
        :stroke-width="1.75"
        aria-hidden="true"
      />{{ state === 'failed' ? text.retry : text.show }}
    </button>
    <p
      role="status"
      aria-live="polite"
      class="m-0 text-sm text-ink-muted"
    >
      {{ statusMessage }}
    </p>
    <div
      v-if="busy"
      ref="canvas"
      data-map-canvas
      class="location-map-canvas h-[clamp(16rem,60vh,28rem)] w-full overflow-hidden rounded-xl border border-border [color-scheme:light]"
      @focusin="mapFocus.entered"
      @focusout="mapFocus.left"
    />
    <p
      data-map-credit
      class="m-0 text-xs text-ink-muted"
    >
      {{ text.creditLabel }} {{ text.credit }}, {{ text.licence }}
      <a
        :href="IGN_LINKS.licensor"
        rel="noreferrer noopener"
        class="text-secondary"
      >{{ text.licensor }}</a>.
      <a
        :href="IGN_LINKS.dataPolicy"
        rel="noreferrer noopener"
        class="text-secondary"
      >{{ text.dataPolicy }}</a>
    </p>
  </section>
</template>

<style scoped>
/*
 * MapLibre gives this container overflow: hidden, which clips the canvas's
 * own focus outline; the container draws the site's focus ring instead.
 */
.location-map-canvas:has(:deep(.maplibregl-canvas:focus-visible)) {
  outline: 0.1875rem solid currentColor;
  outline-offset: 0.1875rem;
}
</style>
