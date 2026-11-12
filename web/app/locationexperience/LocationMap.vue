<script setup lang="ts">
/**
 * The optional map of the confirmed consultation point over the configured
 * IGN style, shown only after an explicit request.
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
 * never when it has since moved elsewhere. The marker is decorative: the HTML
 * consultation states the point. The IGN credit is HTML outside the map.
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
  /** Deployment-configured cartographic style; absent or empty fails safely. */
  styleUrl?: string
  /** The map library import; replaceable so tests need no browser renderer. */
  loadLibrary?: () => Promise<LocationMapLibraryPort>
}>(), { point: undefined, styleUrl: undefined, loadLibrary: loadMapLibrary })

type MapState = 'idle' | 'loading' | 'ready' | 'failed'

const headingId = useId()
const text = computed(() => mapMessages[props.locale])
const state = ref<MapState>('idle')
const busy = computed(() => state.value === 'loading' || state.value === 'ready')
const statusMessage = computed(() => (state.value === 'idle' ? '' : text.value[state.value]))
const control = ref<HTMLButtonElement>()
const canvas = ref<HTMLDivElement>()
let session: LocationMapSession | undefined
// Browsers fire no focusout when a focused element is removed, so focus inside
// the canvas is remembered until it moves elsewhere.
let focusInCanvas = false

function focusEntered(): void {
  focusInCanvas = true
}

function focusLeft(event: FocusEvent): void {
  focusInCanvas = event.relatedTarget instanceof Node && canvas.value?.contains(event.relatedTarget) === true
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
  state.value = next
  if (!reclaim) {
    return
  }
  await nextTick()
  if (document.activeElement === null || document.activeElement === document.body) {
    control.value?.focus()
  }
}

function markerElement(): HTMLElement {
  const marker = document.createElement('span')
  marker.className = 'location-map-marker'
  marker.setAttribute('aria-hidden', 'true')
  return marker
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
      markerElement: markerElement(),
      point: props.point,
    },
    { ready: () => (state.value = 'ready'), failed: () => void close('failed') },
    props.loadLibrary,
  )
}

watch(() => props.point, (point) => session?.update(point))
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
    <p>{{ text.marker }}</p>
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

.location-map-canvas :deep(.location-map-marker) {
  width: 1.25rem;
  height: 1.25rem;
  border: 3px solid #fff;
  border-radius: 50%;
  background: #b3261e;
  box-shadow: 0 0 0 1px #000;
}
</style>
