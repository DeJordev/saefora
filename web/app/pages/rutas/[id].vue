<script setup lang="ts">
import { messages } from '../../i18n/messages'
import RouteDetailPage from '../../routeexperience/RouteDetailPage.vue'

defineOptions({ name: 'GalicianRouteDetailPage' })
</script>

<template>
  <header>{{ messages.gl.brand }}</header>
  <main>
    <RouteDetailPage locale="gl" />
  </main>
  <footer />
</template>
