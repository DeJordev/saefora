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
import { loadMapLibrary } from '../cartography/map-library'
import { openRouteMap, type MapLibraryPort, type RouteMapSession } from './route-map'
import { recognizeRouteMapTrack } from './route-map-track'
import { useMapFocus } from '../cartography/useMapFocus'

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
const mapFocus = useMapFocus(canvas, control)

function close(next: MapState): Promise<void> {
  return mapFocus.removing(() => {
    session?.dispose()
    session = undefined
    state.value = next
  })
}

async function activate(): Promise<void> {
  if (busy.value || track.value === undefined) {
    return
  }
  state.value = 'loading'
  await nextTick()
  if (state.value !== 'loading' || canvas.value === undefined) {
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
  return (active !== null && block.value?.contains(active) === true) || mapFocus.owns()
}

defineExpose({ containsFocus })

watch(() => [props.routeId, props.publicationToken], () => void close('idle'))
onBeforeUnmount(() => session?.dispose())
</script>

<template>
  <section
    ref="block"
    data-route-map
    class="route-map space-y-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
    :aria-labelledby="headingId"
  >
    <h2
      :id="headingId"
      class="m-0 font-heading text-lg font-semibold text-ink"
    >
      {{ text.title }}
    </h2>
    <template v-if="track">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <p class="m-0 max-w-2xl text-sm text-ink-muted">
          {{ text.notice }}
        </p>
        <button
          ref="control"
          data-map-control
          type="button"
          :aria-disabled="busy ? 'true' : undefined"
          class="inline-flex min-h-11 shrink-0 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-5 py-2.5 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
          @click="activate"
        >
          {{ state === 'failed' ? text.retry : text.show }}
        </button>
      </div>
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
        class="route-map-canvas h-[clamp(16rem,60vh,28rem)] w-full overflow-hidden rounded-xl border border-border [color-scheme:light]"
        @focusin="mapFocus.entered"
        @focusout="mapFocus.left"
      />
    </template>
    <p
      v-else
      class="m-0 text-sm text-ink-muted"
    >
      {{ text.unavailable }}
    </p>
    <p
      data-map-credit
      class="m-0 text-xs text-ink-muted"
    >
      {{ text.creditLabel }} {{ text.credit }}, {{ text.licence }}
      <a
        :href="IGN_LICENSOR_URL"
        class="text-secondary"
      >{{ text.licensor }}</a>.
      <a
        :href="IGN_DATA_POLICY_URL"
        class="text-secondary"
      >{{ text.dataPolicy }}</a>
    </p>
  </section>
</template>
