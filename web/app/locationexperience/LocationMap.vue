<script setup lang="ts">
/**
 * The map of the confirmed consultation point over the configured IGN style,
 * loaded automatically once the page is hydrated. With a `prepare` listener it
 * also lets visitors prepare a point on it.
 *
 * Generated HTML discloses the direct connection to IGN servers and reserves
 * the map's height, but loads nothing; without JavaScript the consultation
 * stays complete without it. Mounting starts one attempt. Loading, ready and
 * failure share one polite status line. A missing style fails without
 * contacting anything. A failure shows a retry control, which then stays
 * mounted and keeps focus through loading and success, where it is
 * aria-disabled so one session runs at a time; it retries with a new session
 * at the latest point. There is no automatic retry.
 *
 * While a session runs it follows the `point` prop, which must be the
 * confirmed coordinate, never a draft. Another style replaces the session;
 * unmounting disposes it. When a failure or replacement removes a map
 * descendant that held focus, focus moves to the retry control, or to the
 * block heading when there is none (useMapFocus), also when the browser
 * reports that focus leaving during the removal, and never when it has since
 * moved elsewhere. The marker is decorative: the HTML consultation states the
 * point. The IGN credit is HTML outside the map.
 *
 * Only with a `prepare` listener, a click or tap on the ready map emits the
 * admitted coordinate and politely announces it, never moving focus; it
 * confirms nothing. The `draft` prop, a syntactically valid coordinate, then
 * shows a distinct decorative marker without moving the camera or activating
 * the map, and the HTML explains preparation and both markers by shape.
 * Without a listener, the map neither recognises clicks nor shows the draft.
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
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
// Once a failure shows the retry control, it stays to keep focus through retries.
const retryable = ref(false)
const heading = ref<HTMLHeadingElement>()
const control = ref<HTMLButtonElement>()
const canvas = ref<HTMLDivElement>()
let session: LocationMapSession | undefined
const mapFocus = useMapFocus(canvas, computed(() => control.value ?? heading.value))

function close(next: MapState): Promise<void> {
  return mapFocus.removing(() => {
    session?.dispose()
    session = undefined
    announcement.value = undefined
    retryable.value ||= next === 'failed'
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
    await close('failed')
    return
  }
  state.value = 'loading'
  await nextTick()
  if (state.value !== 'loading' || !canvas.value) {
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
watch(() => props.styleUrl, async () => {
  await close('idle')
  await activate()
})
onMounted(activate)
onBeforeUnmount(() => session?.dispose())
</script>

<template>
  <section
    data-location-map
    class="location-map h-full flex flex-col gap-4 rounded-2xl border border-border bg-surface-subtle p-5 sm:p-6"
    :aria-labelledby="headingId"
  >
    <h2
      :id="headingId"
      ref="heading"
      tabindex="-1"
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
      v-if="retryable"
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
      />{{ text.retry }}
    </button>
    <p
      role="status"
      aria-live="polite"
      :class="state === 'ready' && !announcement ? 'visually-hidden' : 'm-0 min-h-5 text-sm text-ink-muted'"
    >
      {{ statusMessage }}
    </p>
    <div
      v-if="state !== 'failed'"
      ref="canvas"
      data-map-canvas
      class="location-map-canvas grow h-[clamp(16rem,60vh,28rem)] w-full overflow-hidden rounded-xl border border-border [color-scheme:light]"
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
