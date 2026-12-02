<script setup lang="ts">
import { computed } from 'vue'

import { localeOfPath } from '../sitechrome/page-locale'
import SkipLink from '../sitechrome/SkipLink.vue'

defineOptions({ name: 'DefaultLayout' })

const route = useRoute()
const locale = computed(() => localeOfPath(route.path))
</script>

<template>
  <div class="site">
    <SkipLink :locale="locale" />
    <slot />
  </div>
</template>
