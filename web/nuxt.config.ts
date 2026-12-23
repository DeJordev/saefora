import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import tailwindcss from '@tailwindcss/vite'

import { publishedLocales, type Locale } from './app/i18n/locales'
import { detailPath } from './app/routeexperience/navigation-query'
import { territoryPages, territoryPath, territoryTree } from './app/routeexperience/territory'
import { sectionPaths } from './app/sitechrome/site-pages'
import { themeInitScript } from './app/ui/theme'
import { SHELL_ROUTE_ID } from './scripts/route-detail-output.mjs'

// Route page generation (scripts/build-routes.mjs) sets both variables: the
// public input directory of <route id>.json files and an owned output
// directory. The generic build sets neither and contains no route data.
const routeDetailInput = process.env.SAEFORA_ROUTE_DETAIL_INPUT
const routePagesOutput = process.env.SAEFORA_ROUTE_PAGES_OUTPUT

// The shell id has no input, so it renders the generic loading shell.
function routeDetailPaths(directory: string): string[] {
  const ids = readdirSync(directory)
    .filter((file) => file.endsWith('.json'))
    .map((file) => file.slice(0, -'.json'.length))
    .sort()
  return [SHELL_ROUTE_ID, ...ids].flatMap((id) => publishedLocales.map((locale) => detailPath(locale, id)))
}

// Territory pages exist only for the places the published routes cross.
function routeTerritoryPaths(directory: string): string[] {
  const routes = readdirSync(directory)
    .filter((file) => file.endsWith('.json'))
    .map((file) => JSON.parse(readFileSync(join(directory, file), 'utf8')).route)
  return territoryPages(territoryTree(routes))
    .flatMap((segments) => publishedLocales.map((locale) => territoryPath(locale, segments)))
}

const territoryRoutePaths = routeDetailInput ? routeTerritoryPaths(routeDetailInput) : []

// Path tables name every locale; only the published ones have pages.
const publishedPaths = (paths: Record<Locale, string>) => publishedLocales.map((locale) => paths[locale])

export default defineNuxtConfig({
  typescript: {
    strict: true,
  },
  css: ['~/styles/main.css'],
  vite: {
    // @tailwindcss/vite currently targets Vite 6/7 types while Nuxt 4.5 resolves Vite types separately.
    plugins: [tailwindcss() as never],
  },
  app: {
    head: {
      // Inline component styles precede the global stylesheet in the
      // document, so the layer order must be declared before any of them;
      // otherwise @layer components is created first and loses to base.
      style: [
        { innerHTML: '@layer reset, theme, tokens, base, layout, components, utilities;', tagPriority: 'critical' },
      ],
      script: [
        { innerHTML: themeInitScript, tagPriority: 'critical' },
      ],
      // Only the body font is preloaded: it paints most of every page, while
      // headings may swap in later without shifting layout.
      link: [
        { rel: 'icon', href: '/favicon.ico', sizes: '32x32' },
        { rel: 'icon', href: '/favicon.svg', type: 'image/svg+xml' },
        { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
        { rel: 'preload', href: '/fonts/inter-latin-wght-normal.woff2', as: 'font', type: 'font/woff2', crossorigin: '' },
      ],
      meta: [
        { name: 'theme-color', content: '#F7F8F6', media: '(prefers-color-scheme: light)' },
        { name: 'theme-color', content: '#0F171A', media: '(prefers-color-scheme: dark)' },
      ],
    },
  },
  runtimeConfig: {
    public: {
      // The route detail map style. Static pages embed the value at build
      // time, so NUXT_PUBLIC_ROUTE_MAP_STYLE_URL must be set when generating
      // them; changing it later requires a rebuild.
      routeMapStyleUrl: 'https://vt-mapabase.idee.es/files/styles/mapaBase_scn_color1_CNIG.json',
      // Whether pages may link the territory index.
      hasTerritoryPages: territoryRoutePaths.length > 0,
    },
  },
  experimental: {
    // The public build manifest lists every prerendered path, which would
    // disclose route ids outside the guarded artifacts. Pages link with
    // ordinary anchors, so client navigation never needs it.
    appManifest: false,
  },
  nitro: {
    ...(routePagesOutput ? { output: { dir: routePagesOutput } } : {}),
    prerender: {
      // Pages are reached both with and without a trailing slash and written
      // to one file. One at a time, the same request always writes last;
      // concurrent writes could mix both or differ between builds.
      concurrency: 1,
      // Catalogue shells and the location entry are generated explicitly
      // rather than discovered through crawled entry links; they carry no
      // route facts or coordinates.
      routes: [
        ...Object.values(sectionPaths).flatMap(publishedPaths),
        ...(routeDetailInput ? [...routeDetailPaths(routeDetailInput), ...territoryRoutePaths] : []),
      ],
    },
  },
})
