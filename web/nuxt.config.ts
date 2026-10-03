export default defineNuxtConfig({
  typescript: {
    strict: true,
  },
  nitro: {
    prerender: {
      // Catalogue shells are generated explicitly rather than discovered
      // through crawled entry links; they carry no route facts.
      routes: ['/rutas/', '/es/rutas/'],
    },
  },
})
