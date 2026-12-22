<script setup lang="ts">
/**
 * The catalogue map: approximate markers of the loaded routes over the
 * configured IGN style, loaded automatically once the page is hydrated, and
 * the explicit area controls. Can be collapsed/expanded locally without
 * disposing the map session or persisting state.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'

import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { openCatalogueMap, type CatalogueMapSession, type CatalogueMarker, type MapView } from './catalogue-map'
import { approximatePosition } from './catalogue-map-geometry'
import type { Bbox } from './navigation-query'
import { displayRouteName } from './route-facts'
import { useMapFocus } from '../cartography/useMapFocus'

const IGN_LICENSOR_URL = 'https://www.scne.es/'
const IGN_DATA_POLICY_URL = 'https://www.ign.es/web/ign/portal/politica-datos'

const props = defineProps<{
  locale: Locale
  /** Deployment-configured cartographic style. */
  styleUrl: string
  /** The loaded routes, in list order. */
  routes: readonly RouteSummary[]
  /** Whether further pages remain unloaded. */
  moreRemaining: boolean
  /** The area the results are limited to, when one is applied. */
  appliedArea?: Bbox
  selectedRouteId?: string
  /** View of a map activated earlier in this tab, recreated without a new request. */
  restoredView?: MapView
}>()

const emit = defineEmits<{
  /** The visitor searched the visible area. */
  apply: [area: Bbox]
  /** The visitor removed the applied area. */
  reset: []
  /** The visitor activated a route's marker. */
  select: [routeId: string]
}>()

type MapState = 'idle' | 'loading' | 'ready' | 'failed'

const headingId = useId()
const bodyId = useId()
const expanded = ref(true)
const text = computed(() => messages[props.locale].catalogueMap)
const state = ref<MapState>('idle')
const busy = computed(() => state.value === 'loading' || state.value === 'ready')
const moved = ref(props.restoredView?.pendingArea === true)
const invalidArea = ref(false)
const statusMessage = computed(() => {
  if (invalidArea.value) return text.value.invalidArea
  return state.value === 'idle' ? '' : text.value[state.value]
})
const areaMessage = computed(() => {
  if (busy.value && moved.value) return text.value.pendingArea
  if (props.appliedArea !== undefined) return text.value.appliedArea
  return busy.value ? text.value.allRoutes : ''
})
const resettable = computed(() => props.appliedArea !== undefined || busy.value)
const markers = computed(() => props.routes.flatMap(route => routeMarker(route)))
const unplaced = computed(() => markers.value.length < props.routes.length)
// Once a failure shows the retry control, it stays to keep focus through retries.
const retryable = ref(false)
const control = ref<HTMLButtonElement>()
const canvas = ref<HTMLDivElement>()
let session: CatalogueMapSession | undefined
const mapFocus = useMapFocus(canvas, control)

function routeMarker(route: RouteSummary): CatalogueMarker[] {
  const position = approximatePosition(route.bbox)
  if (position === undefined) return []
  const name = displayRouteName(route, props.locale)
  return [{ id: route.id, position, name: name.text, lang: name.lang ?? props.locale, approximation: text.value.markerApproximation }]
}

function close(next: MapState): Promise<void> {
  return mapFocus.removing(() => {
    session?.dispose()
    session = undefined
    moved.value = false
    invalidArea.value = false
    retryable.value ||= next === 'failed'
    state.value = next
  })
}

async function activate(view: MapView | undefined): Promise<void> {
  if (busy.value) return
  state.value = 'loading'
  await nextTick()
  open(view)
}

function open(view: MapView | undefined): void {
  if (state.value !== 'loading' || !canvas.value) return
  session = openCatalogueMap(
    { container: canvas.value, styleUrl: props.styleUrl, uiStrings: { ...text.value.controls }, area: props.appliedArea, view },
    {
      ready: () => (state.value = 'ready'),
      failed: () => void close('failed'),
      moved: () => {
        moved.value = true
        invalidArea.value = false
      },
      selected: routeId => emit('select', routeId),
    },
  )
  session.setMarkers(markers.value)
  session.select(props.selectedRouteId)
}

function search(): void {
  const area = session?.visibleArea()
  if (area === undefined) {
    invalidArea.value = true
    return
  }
  moved.value = false
  invalidArea.value = false
  emit('apply', area)
}

function reset(): void {
  if (!resettable.value) return
  moved.value = false
  invalidArea.value = false
  session?.showGalicia()
  if (props.appliedArea !== undefined) emit('reset')
}

/** The view of a ready map, for restoring it on a same-tab return. */
function activatedView(): MapView | undefined {
  const view = state.value === 'ready' ? session?.currentView() : undefined
  return view === undefined ? undefined : { ...view, pendingArea: moved.value }
}

defineExpose({ activatedView })

watch(markers, current => session?.setMarkers(current))
onMounted(() => activate(props.restoredView))
watch(() => props.selectedRouteId, routeId => session?.select(routeId))
onBeforeUnmount(() => session?.dispose())
</script>

<template>
  <section
    data-catalogue-map
    class="catalogue-map flex flex-col gap-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
    :aria-labelledby="headingId"
  >
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div class="flex flex-col gap-1.5">
        <h2
          :id="headingId"
          class="m-0 font-heading text-lg font-semibold text-ink"
        >
          {{ text.title }}
        </h2>
        <p class="m-0 text-sm text-ink-muted">
          {{ text.notice }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          data-map-toggle
          type="button"
          :aria-expanded="expanded ? 'true' : 'false'"
          :aria-controls="bodyId"
          class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-ink transition-colors hover:bg-paper focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @click="expanded = !expanded"
        >
          {{ expanded ? text.hideMap : text.showMap }}
        </button>
        <button
          v-if="retryable"
          ref="control"
          data-map-control
          type="button"
          :aria-disabled="busy ? 'true' : undefined"
          class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-primary bg-primary px-4 py-2 text-sm font-semibold text-on-primary transition-opacity hover:opacity-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-70"
          @click="activate(undefined)"
        >
          {{ text.retry }}
        </button>
        <button
          v-if="busy && expanded"
          data-area-search
          type="button"
          class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-ink transition-colors hover:bg-paper focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
          @click="search"
        >
          {{ text.search }}
        </button>
        <button
          data-area-reset
          type="button"
          :aria-disabled="resettable ? undefined : 'true'"
          class="inline-flex min-h-11 cursor-pointer items-center justify-center rounded-full border border-border-strong bg-surface px-4 py-2 text-sm font-semibold text-ink transition-colors hover:bg-paper focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus aria-disabled:cursor-not-allowed aria-disabled:opacity-60"
          @click="reset"
        >
          {{ text.reset }}
        </button>
      </div>
    </div>
    <div
      v-show="expanded"
      :id="bodyId"
      class="flex flex-col gap-3"
    >
      <p
        role="status"
        aria-live="polite"
        class="m-0 min-h-10 text-sm text-ink-muted sm:min-h-5"
      >
        {{ statusMessage }}
      </p>
      <p
        data-area-state
        class="m-0 text-sm font-medium text-ink"
      >
        {{ areaMessage }}
      </p>
      <div
        v-if="busy"
        class="flex flex-col gap-1 text-xs text-ink-muted"
      >
        <p class="m-0">
          {{ text.approximate }}
        </p>
        <p
          v-if="moreRemaining"
          class="m-0"
        >
          {{ text.moreRemaining }}
        </p>
        <p
          v-if="unplaced"
          class="m-0"
        >
          {{ text.unplaced }}
        </p>
      </div>
      <noscript>{{ text.noScript }}</noscript>
      <div
        v-if="state !== 'failed'"
        ref="canvas"
        data-map-canvas
        class="catalogue-map-canvas h-[clamp(16rem,50vh,26rem)] w-full overflow-hidden rounded-xl border border-border [color-scheme:light]"
        @focusin="mapFocus.entered"
        @focusout="mapFocus.left"
      />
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
    </div>
  </section>
</template>
