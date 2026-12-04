<script setup lang="ts">
/**
 * Accessible slide-over drawer built on Reka UI (`DialogRoot`) with focus
 * trapping, Escape key dismissal and reduced-motion friendly presentation.
 */
import { X } from 'lucide-vue-next'
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from 'reka-ui'

import type { Locale } from '../i18n/messages'
import { uiMessages } from './messages'

withDefaults(defineProps<{
  open?: boolean
  title: string
  description?: string
  locale?: Locale
  side?: 'left' | 'right'
  disablePortal?: boolean
}>(), {
  open: undefined,
  description: undefined,
  locale: 'gl',
  side: 'right',
  disablePortal: false,
})

const emit = defineEmits<{
  'update:open': [value: boolean]
}>()
</script>

<template>
  <DialogRoot
    :open="open"
    @update:open="emit('update:open', $event)"
  >
    <DialogTrigger
      v-if="$slots.trigger"
      as-child
    >
      <slot name="trigger" />
    </DialogTrigger>

    <DialogPortal :disabled="disablePortal">
      <DialogOverlay class="fixed inset-0 z-40 bg-ink/40 backdrop-blur-[1px]" />
      <DialogContent
        :class="[
          'fixed inset-y-0 z-50 flex w-full max-w-xs flex-col border-border bg-surface p-5 text-ink shadow-lg focus-visible:outline-none sm:max-w-sm',
          side === 'left' ? 'left-0 border-r' : 'right-0 border-l',
        ]"
      >
        <div class="flex items-start justify-between gap-3 border-b border-border pb-4">
          <div>
            <DialogTitle class="font-heading text-lg font-bold text-ink">
              {{ title }}
            </DialogTitle>
            <DialogDescription
              v-if="description"
              class="mt-1 text-sm text-ink-muted"
            >
              {{ description }}
            </DialogDescription>
          </div>
          <DialogClose
            class="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-full border border-border bg-surface text-ink hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
            :aria-label="uiMessages[locale].sheet.close"
          >
            <X
              class="size-4"
              :stroke-width="1.75"
              aria-hidden="true"
            />
          </DialogClose>
        </div>

        <div class="mt-4 flex-1 overflow-y-auto">
          <slot />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
