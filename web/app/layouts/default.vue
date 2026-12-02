<script setup lang="ts">
import { computed } from 'vue'

import SiteFooter from '../sitechrome/SiteFooter.vue'
import SiteHeader from '../sitechrome/SiteHeader.vue'
import { sitePageOf } from '../sitechrome/site-pages'
import SkipLink from '../sitechrome/SkipLink.vue'

defineOptions({ name: 'DefaultLayout' })

const route = useRoute()
const page = computed(() => sitePageOf(route.path))
</script>

<!-- Every page renders exactly one main landmark with id="main-content" between the shared header and footer. -->
<template>
  <div class="site">
    <SkipLink :locale="page.locale" />
    <SiteHeader :page="page" />
    <slot />
    <SiteFooter :page="page" />
  </div>
</template>
