<script setup lang="ts">
import ServiceState from '../../components/ServiceState.vue'
import { messages } from '../../i18n/messages'

defineOptions({ name: 'SpanishHomePage' })

useHead({
  title: messages.es.brand,
  htmlAttrs: { lang: 'es' },
  link: [
    { rel: 'canonical', href: 'https://saefora.com/es/' },
    { rel: 'alternate', hreflang: 'gl', href: 'https://saefora.com/' },
  ],
})
</script>

<template>
  <header>{{ messages.es.brand }}</header>
  <main>
    <p>{{ messages.es.presentation }}</p>
    <ServiceState locale="es" />
  </main>
  <footer />
</template>
