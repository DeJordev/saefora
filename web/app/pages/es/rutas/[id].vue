<script setup lang="ts">
import { messages } from '../../../i18n/messages'
import RouteDetailPage from '../../../routeexperience/RouteDetailPage.vue'

defineOptions({ name: 'SpanishRouteDetailPage' })
</script>

<template>
  <header>{{ messages.es.brand }}</header>
  <main>
    <RouteDetailPage locale="es" />
  </main>
  <footer />
</template>
