<script setup lang="ts">
/**
 * The optional catalogue map: approximate markers of the loaded routes over
 * the configured IGN style, shown only after an explicit request, and the
 * explicit area controls.
 *
 * Before activation, including in generated HTML, the block explains that the
 * map contacts external cartography servers and loads nothing. The activation
 * control behaves as in the route detail map: it keeps focus, has one attempt
 * at a time and retries only on request after a failure. A failure or
 * unmount removes the map; focus a removed map descendant held returns to the
 * control, never when it has since moved elsewhere.
 *
 * Moving the map only marks the view as pending. "Buscar nesta zona" emits the
 * visible area, or explains that the view cannot be searched and changes
 * nothing. "Ver toda Galicia" returns the map to Galicia and emits a reset
 * only when an area is applied; it stays available without the map so an
 * applied area can always be removed, and both controls stay mounted so a
 * request they start never takes their focus. Markers and selection follow
 * the props; the component never requests routes.
 *
 * A restored view recreates a map that was activated in this tab at that
 * view, with its canvas in the first render so the page layout is complete
 * when the router restores scrolling, and without moving focus. Only a ready
 * map reports its view for such a restoration.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'

import type { RouteSummary } from '../../generated/types.gen'
import { messages, type Locale } from '../i18n/messages'
import { openCatalogueMap, type CatalogueMapSession, type CatalogueMarker, type MapView } from './catalogue-map'
import { approximatePosition } from './catalogue-map-geometry'
import type { Bbox } from './navigation-query'
import { displayText } from './route-facts'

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
const text = computed(() => messages[props.locale].catalogueMap)
const state = ref<MapState>(props.restoredView === undefined ? 'idle' : 'loading')
const busy = computed(() => state.value === 'loading' || state.value === 'ready')
const moved = ref(false)
const invalidArea = ref(false)
const statusMessage = computed(() => {
  if (invalidArea.value) {
    return text.value.invalidArea
  }
  return state.value === 'idle' ? '' : text.value[state.value]
})
const areaMessage = computed(() => {
  if (busy.value && moved.value) {
    return text.value.pendingArea
  }
  if (props.appliedArea !== undefined) {
    return text.value.appliedArea
  }
  return busy.value ? text.value.allRoutes : ''
})
const resettable = computed(() => props.appliedArea !== undefined || busy.value)
const markers = computed(() => props.routes.flatMap((route) => routeMarker(route)))
const unplaced = computed(() => markers.value.length < props.routes.length)
const control = ref<HTMLButtonElement>()
const canvas = ref<HTMLDivElement>()
let session: CatalogueMapSession | undefined
// Browsers fire no focusout when a focused element is removed, so a map
// descendant that held focus is remembered until focus moves elsewhere.
let mapHeldFocus = false

function routeMarker(route: RouteSummary): CatalogueMarker[] {
  const position = approximatePosition(route.bbox)
  if (position === undefined) {
    return []
  }
  const name = displayText(route.name, props.locale)
  return [{ id: route.id, position, name: name.text, lang: name.lang ?? props.locale, approximation: text.value.markerApproximation }]
}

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
  moved.value = false
  invalidArea.value = false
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
  if (busy.value) {
    return
  }
  state.value = 'loading'
  await nextTick()
  open(undefined)
}

function open(view: MapView | undefined): void {
  if (state.value !== 'loading' || canvas.value === undefined) {
    return
  }
  session = openCatalogueMap(
    { container: canvas.value, styleUrl: props.styleUrl, uiStrings: { ...text.value.controls }, area: props.appliedArea, view },
    {
      ready: () => (state.value = 'ready'),
      failed: () => void close('failed'),
      moved: () => {
        moved.value = true
        invalidArea.value = false
      },
      selected: (routeId) => emit('select', routeId),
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
  if (!resettable.value) {
    return
  }
  moved.value = false
  invalidArea.value = false
  session?.showGalicia()
  if (props.appliedArea !== undefined) {
    emit('reset')
  }
}

/** The view of a ready map, for restoring it on a same-tab return. */
function activatedView(): MapView | undefined {
  return state.value === 'ready' ? session?.currentView() : undefined
}

defineExpose({ activatedView })

watch(markers, (current) => session?.setMarkers(current))
onMounted(() => open(props.restoredView))
watch(() => props.selectedRouteId, (routeId) => session?.select(routeId))
onBeforeUnmount(() => session?.dispose())
</script>

<template>
  <section
    data-catalogue-map
    class="catalogue-map"
    :aria-labelledby="headingId"
  >
    <h2 :id="headingId">
      {{ text.title }}
    </h2>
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
    <p data-area-state>
      {{ areaMessage }}
    </p>
    <button
      v-if="busy"
      data-area-search
      type="button"
      @click="search"
    >
      {{ text.search }}
    </button>
    <button
      data-area-reset
      type="button"
      :aria-disabled="resettable ? undefined : 'true'"
      @click="reset"
    >
      {{ text.reset }}
    </button>
    <template v-if="busy">
      <p>{{ text.approximate }}</p>
      <p v-if="moreRemaining">
        {{ text.moreRemaining }}
      </p>
      <p v-if="unplaced">
        {{ text.unplaced }}
      </p>
      <div
        ref="canvas"
        data-map-canvas
        class="catalogue-map-canvas"
        @focusin="focusEnteredMap"
        @focusout="focusLeftMap"
      />
    </template>
    <p data-map-credit>
      {{ text.creditLabel }} {{ text.credit }}, {{ text.licence }}
      <a :href="IGN_LICENSOR_URL">{{ text.licensor }}</a>.
      <a :href="IGN_DATA_POLICY_URL">{{ text.dataPolicy }}</a>
    </p>
  </section>
</template>

<style scoped>
.catalogue-map-canvas {
  width: 100%;
  height: clamp(16rem, 50vh, 26rem);
}

/* Markers are created by the map session, outside this template. */
.catalogue-map-canvas :deep(.catalogue-map-marker) {
  width: 1.25rem;
  height: 1.25rem;
  padding: 0;
  border: 0.125rem solid #ffffff;
  border-radius: 50%;
  background: #b0004f;
  box-shadow: 0 0 0 0.0625rem #000000;
  cursor: pointer;
}

/* Selection is shown by size and a ring, not by colour alone. */
.catalogue-map-canvas :deep(.catalogue-map-marker[aria-pressed='true']) {
  width: 1.75rem;
  height: 1.75rem;
  box-shadow: 0 0 0 0.1875rem #000000;
}

.catalogue-map-canvas :deep(.catalogue-map-marker-label) {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
</style>
