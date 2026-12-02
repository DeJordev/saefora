import type { VueWrapper } from '@vue/test-utils'

import DefaultLayout from '../../app/layouts/default.vue'

/** One link of a site navigation as a visitor perceives it. */
export type ChromeLink = { text: string, href: string | undefined, current: string | undefined }

type SectionLink = [text: string, href: string, key: string]

const experienceLinks: Record<'gl' | 'es', SectionLink[]> = {
  gl: [['Rutas', '/rutas/', 'routes'], ['Localizacións', '/localizacions/', 'locations'], ['Observacións', '/observacions/', 'observations']],
  es: [['Rutas', '/es/rutas/', 'routes'], ['Localizaciones', '/es/localizaciones/', 'locations'], ['Observaciones', '/es/observaciones/', 'observations']],
}

const serviceLinks: Record<'gl' | 'es', SectionLink[]> = {
  gl: [
    ['Metodoloxía', '/metodoloxia/', 'methodology'],
    ['Fontes e licenzas', '/fontes-e-licenzas/', 'sources'],
    ['Privacidade e condicións', '/privacidade-e-condicions/', 'privacy'],
    ['Estado do servizo', '/estado-do-servizo/', 'status'],
  ],
  es: [
    ['Metodología', '/es/metodologia/', 'methodology'],
    ['Fuentes y licencias', '/es/fuentes-y-licencias/', 'sources'],
    ['Privacidad y condiciones', '/es/privacidad-y-condiciones/', 'privacy'],
    ['Estado del servicio', '/es/estado-del-servicio/', 'status'],
  ],
}

/** Labels of the banner and footer navigations. */
export const navigationLabels = {
  gl: { sections: 'Seccións', service: 'Sobre o servizo' },
  es: { sections: 'Secciones', service: 'Sobre el servicio' },
}

const marked = (links: SectionLink[], current?: string, position = 'page'): ChromeLink[] =>
  links.map(([text, href, key]) => ({ text, href, current: key === current ? position : undefined }))

/** Expected banner navigation links, marking `current` with `position`. */
export function expectedSectionLinks(locale: 'gl' | 'es', current?: string, position = 'page'): ChromeLink[] {
  return marked(experienceLinks[locale], current, position)
}

/** Expected footer navigation links, marking `current` as the page. */
export function expectedServiceLinks(locale: 'gl' | 'es', current?: string): ChromeLink[] {
  return marked(serviceLinks[locale], current)
}

/** Links of the navigation with the given accessible label. */
export function navigationLinks(wrapper: VueWrapper, label: string): ChromeLink[] {
  return wrapper.get(`nav[aria-label="${label}"]`).findAll('a').map((link) => ({
    text: link.text(),
    href: link.attributes('href'),
    current: link.attributes('aria-current'),
  }))
}

/**
 * Components that stand in for Nuxt's NuxtLayout when a test mounts app.vue:
 * the real default layout, so the site chrome surrounds the page.
 */
export const layoutStubs = { NuxtLayout: DefaultLayout }
