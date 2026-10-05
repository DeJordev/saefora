<script setup lang="ts">
/**
 * The optional map of one shown route publication: its whole track over the
 * configured IGN style, shown only after an explicit request.
 *
 * Before activation, including in generated HTML, the block explains that the
 * map contacts external cartography servers and loads nothing. The control
 * stays mounted and keeps focus through loading and success, where it is
 * aria-disabled so a session has one attempt at a time; after a failure the
 * same control retries with a new session. Loading, ready and failure are
 * announced on one polite status line. There is no automatic retry.
 *
 * The map belongs to the publication named by routeId and publicationToken.
 * Another token or route removes it and returns to explicit activation, so a
 * previous track never stays beside new facts; the same token keeps it with
 * its viewport. Unmounting disposes it. When a failure or replacement removes
 * a map descendant that held focus, focus returns to the control, but never
 * when focus has since moved elsewhere. A malformed track only states that
 * the map is unavailable. The IGN credit is HTML outside the map.
 */
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'

import { messages, type Locale } from '../i18n/messages'
import { loadMapLibrary, openRouteMap, type MapLibraryPort, type RouteMapSession } from './route-map'
import { recognizeRouteMapTrack } from './route-map-track'

const IGN_LICENSOR_URL = 'https://www.scne.es/'
const IGN_DATA_POLICY_URL = 'https://www.ign.es/web/ign/portal/politica-datos'

const props = withDefaults(defineProps<{
  locale: Locale
  routeId: string
  publicationToken: string
  /** The publication's track as received; recognized here, never fetched. */
  track: unknown
  /** Deployment-configured cartographic style. */
  styleUrl: string
  /** The map library import; replaceable so tests need no browser renderer. */
  loadLibrary?: () => Promise<MapLibraryPort>
}>(), { loadLibrary: loadMapLibrary })

type MapState = 'idle' | 'loading' | 'ready' | 'failed'

const headingId = useId()
const text = computed(() => messages[props.locale].routeMap)
const track = computed(() => recognizeRouteMapTrack(props.track))
const state = ref<MapState>('idle')
const busy = computed(() => state.value === 'loading' || state.value === 'ready')
const statusMessage = computed(() => (state.value === 'idle' ? '' : text.value[state.value]))
const block = ref<HTMLElement>()
const control = ref<HTMLButtonElement>()
const canvas = ref<HTMLDivElement>()
let session: RouteMapSession | undefined
// Browsers fire no focusout when a focused element is removed, so a map
// descendant that held focus is remembered until focus moves elsewhere.
let mapHeldFocus = false

function focusEnteredMap(): void {
  mapHeldFocus = true
}

function focusLeftMap(event: FocusEvent): void {
  mapHeldFocus = event.relatedTarget instanceof Node && canvas.value?.contains(event.relatedTarget) === true
}

// Whether focus is on a map descendant, or was until the map removed it.
function mapOwnsFocus(): boolean {
  const active = document.activeElement
  if (active !== null && active !== document.body) {
    return canvas.value?.contains(active) === true
  }
  return mapHeldFocus
}

async function close(next: MapState): Promise<void> {
  const reclaimFocus = mapOwnsFocus()
  session?.dispose()
  session = undefined
  mapHeldFocus = false
  state.value = next
  if (!reclaimFocus) {
    return
  }
  await nextTick()
  if (document.activeElement === null || document.activeElement === document.body) {
    control.value?.focus()
  }
}

async function activate(): Promise<void> {
  if (busy.value || track.value === undefined) {
    return
  }
  session?.dispose()
  state.value = 'loading'
  await nextTick()
  if (state.value !== 'loading' || canvas.value === undefined || session !== undefined) {
    return
  }
  session = openRouteMap(
    { container: canvas.value, styleUrl: props.styleUrl, track: track.value, uiStrings: { ...text.value.controls } },
    { ready: () => (state.value = 'ready'), failed: () => void close('failed') },
    props.loadLibrary,
  )
}

/** Whether focus is inside this block, including a map descendant it removed. */
function containsFocus(): boolean {
  const active = document.activeElement
  return (active !== null && block.value?.contains(active) === true) || mapOwnsFocus()
}

defineExpose({ containsFocus })

watch(() => [props.routeId, props.publicationToken], () => void close('idle'))
onBeforeUnmount(() => session?.dispose())
</script>

<template>
  <section
    ref="block"
    data-route-map
    class="route-map"
    :aria-labelledby="headingId"
  >
    <h2 :id="headingId">
      {{ text.title }}
    </h2>
    <template v-if="track">
      <p>{{ text.notice }}</p>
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
        class="route-map-canvas"
        @focusin="focusEnteredMap"
        @focusout="focusLeftMap"
      />
    </template>
    <p v-else>
      {{ text.unavailable }}
    </p>
    <p data-map-credit>
      {{ text.creditLabel }} {{ text.credit }}, {{ text.licence }}
      <a :href="IGN_LICENSOR_URL">{{ text.licensor }}</a>.
      <a :href="IGN_DATA_POLICY_URL">{{ text.dataPolicy }}</a>
    </p>
  </section>
</template>

<style scoped>
.route-map-canvas {
  width: 100%;
  height: clamp(16rem, 60vh, 28rem);
}
</style>
