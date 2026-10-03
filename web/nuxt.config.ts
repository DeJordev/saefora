export default defineNuxtConfig({
  typescript: {
    strict: true,
  },
  nitro: {
    prerender: {
      // Catalogue shells are not linked from the entry pages yet, so the
      // crawler cannot discover them; they carry no route facts.
      routes: ['/rutas/', '/es/rutas/'],
    },
  },
})
