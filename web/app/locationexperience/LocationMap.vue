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
 * removes a map descendant that held focus, focus returns to the control,
 * also when the browser reports that focus leaving during the removal, and
 * never when it has since moved elsewhere. The marker is decorative: the HTML
 * consultation states the point. The IGN credit is HTML outside the map.
 *
 * Only with a `prepare` listener, a click or tap on the ready map emits the
 * admitted coordinate and politely announces it, never moving focus; it
 * confirms nothing. The `draft` prop, a syntactically valid coordinate, then
 * shows a distinct decorative marker without moving the camera or activating
 * the map, and the HTML explains preparation and both markers by shape.
 * Without a listener, the map neither recognises clicks nor shows the draft.
 */
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'

import type { Coordinate } from '../../generated/types.gen'
import type { Locale } from '../i18n/messages'
import { loadMapLibrary } from '../cartography/map-library'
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
// Focus inside the canvas is remembered until it moves elsewhere, as removing
// the focused element leaves no active element to ask.
let focusInCanvas = false
// Bumped whenever focus enters or leaves, so a deferred forgetting is dropped once outdated.
let focusChanges = 0

function focusEntered(): void {
  focusChanges += 1
  focusInCanvas = true
}

/**
 * Focus moving to another element is settled at once. Focus leaving for no
 * element is forgotten only after the current task: some browsers report it
 * on a focused descendant while the map removes it, just before the failure
 * that must still reclaim that focus.
 */
function focusLeft(event: FocusEvent): void {
  const change = ++focusChanges
  if (event.relatedTarget instanceof Node) {
    focusInCanvas = canvas.value?.contains(event.relatedTarget) === true
    return
  }
  queueMicrotask(() => {
    if (change === focusChanges) {
      focusInCanvas = false
    }
  })
}

function canvasOwnsFocus(): boolean {
  const active = document.activeElement
  if (active !== null && active !== document.body) {
    return canvas.value?.contains(active) === true
  }
  return focusInCanvas
}

async function close(next: MapState): Promise<void> {
  const reclaim = canvasOwnsFocus()
  session?.dispose()
  session = undefined
  focusInCanvas = false
  announcement.value = undefined
  state.value = next
  if (!reclaim) {
    return
  }
  await nextTick()
  if (document.activeElement === null || document.activeElement === document.body) {
    control.value?.focus()
  }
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
    class="location-map"
    :aria-labelledby="headingId"
  >
    <h2 :id="headingId">
      {{ text.title }}
    </h2>
    <p>{{ text.notice }}</p>
    <template v-if="preparing">
      <p>{{ text.preparation }}</p>
      <ul
        data-map-legend
        class="location-map-legend"
      >
        <li>
          <span
            class="location-map-marker"
            aria-hidden="true"
          />
          {{ text.legend.confirmed }}
        </li>
        <li>
          <span
            class="location-map-marker location-map-marker--draft"
            aria-hidden="true"
          />
          {{ text.legend.draft }}
        </li>
      </ul>
    </template>
    <p v-else>
      {{ text.marker }}
    </p>
    <button
      ref="control"
      data-map-control
      type="button"
      :aria-disabled="busy ? 'true' : undefined"
      @click="activate"
    >
      {{ state === 'failed' ? text.retry : text.show }}
    </button>
    <p
      role="status"
      aria-live="polite"
    >
      {{ statusMessage }}
    </p>
    <div
      v-if="busy"
      ref="canvas"
      data-map-canvas
      class="location-map-canvas"
      @focusin="focusEntered"
      @focusout="focusLeft"
    />
    <p data-map-credit>
      {{ text.creditLabel }} {{ text.credit }}, {{ text.licence }}
      <a
        :href="IGN_LINKS.licensor"
        rel="noreferrer noopener"
      >{{ text.licensor }}</a>.
      <a
        :href="IGN_LINKS.dataPolicy"
        rel="noreferrer noopener"
      >{{ text.dataPolicy }}</a>
    </p>
  </section>
</template>

<style scoped>
.location-map-canvas {
  width: 100%;
  height: clamp(16rem, 60vh, 28rem);
}

/*
 * MapLibre gives this container overflow: hidden, which clips the canvas's
 * own focus outline; the container draws the site's focus ring instead.
 */
.location-map-canvas:has(:deep(.maplibregl-canvas:focus-visible)) {
  outline: 0.1875rem solid currentColor;
  outline-offset: 0.1875rem;
}

/* Map markers are created outside the template, hence :deep; legend swatches share them. */
.location-map :deep(.location-map-marker) {
  display: inline-block;
  box-sizing: border-box;
  width: 1.25rem;
  height: 1.25rem;
  border: 3px solid #fff;
  border-radius: 50%;
  background: #b3261e;
  box-shadow: 0 0 0 1px #000;
}

.location-map :deep(.location-map-marker--draft) {
  border: 3px dashed #0b57d0;
  border-radius: 0;
  background: transparent;
  box-shadow: 0 0 0 1px #fff, inset 0 0 0 1px #fff;
}

.location-map-legend {
  padding: 0;
  list-style: none;
}

.location-map-legend .location-map-marker {
  margin-inline-end: 0.5rem;
  vertical-align: middle;
}
</style>
