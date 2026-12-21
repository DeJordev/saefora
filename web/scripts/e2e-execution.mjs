/**
 * Proves that a managed browser run executed the tests it was meant to run.
 *
 * Playwright's own exit status cannot distinguish a run that asserted every
 * required behaviour from one that discovered nothing, skipped tests or
 * passed after a retry. This module compares the machine-readable report of
 * each scenario pass with an explicit, versioned inventory of test identities.
 * The inventory is written by hand and is never derived from a report.
 */
import { readFile } from 'node:fs/promises'

const separator = ' › '

/**
 * Required test identities per managed scenario, as
 * "project › file › describe titles › test title". Locale is part of each
 * title; the map cases name their viewport in a describe title. Adding, renaming or removing a
 * browser test requires changing this list in the same commit.
 */
export const requiredInventory = {
  ready: [
    'chromium › trust-and-methodology.spec.ts › at 320 px without JavaScript › gl: reads and switches language across the four editorial pages by keyboard',
    'chromium › trust-and-methodology.spec.ts › at 320 px without JavaScript › es: reads and switches language across the four editorial pages by keyboard',
    'chromium › trust-and-methodology.spec.ts › gl: editorial pages and live service status pass automated accessibility checks',
    'chromium › trust-and-methodology.spec.ts › es: editorial pages and live service status pass automated accessibility checks',
    'chromium › visual-system.spec.ts › gl: every page starts with a visible skip link to its main content',
    'chromium › visual-system.spec.ts › gl: pages read in the self-hosted fonts at 16 px in light and dark schemes',
    'chromium › visual-system.spec.ts › es: every page starts with a visible skip link to its main content',
    'chromium › visual-system.spec.ts › es: pages read in the self-hosted fonts at 16 px in light and dark schemes',
    'chromium › visual-system.spec.ts › en: every page starts with a visible skip link to its main content',
    'chromium › visual-system.spec.ts › en: pages read in the self-hosted fonts at 16 px in light and dark schemes',
    'chromium › visual-system.spec.ts › fr: every page starts with a visible skip link to its main content',
    'chromium › visual-system.spec.ts › fr: pages read in the self-hosted fonts at 16 px in light and dark schemes',
    'chromium › visual-system.spec.ts › de: every page starts with a visible skip link to its main content',
    'chromium › visual-system.spec.ts › de: pages read in the self-hosted fonts at 16 px in light and dark schemes',
    'chromium › locales.spec.ts › gl: every section declares its language, fits narrow and zoomed viewports and passes Axe',
    'chromium › locales.spec.ts › gl: changing language by keyboard keeps the query and fragment of routes and locations',
    'chromium › locales.spec.ts › gl without JavaScript at 320 px › gl: opens the language menu and reaches every other home page',
    'chromium › locales.spec.ts › es: every section declares its language, fits narrow and zoomed viewports and passes Axe',
    'chromium › locales.spec.ts › es: changing language by keyboard keeps the query and fragment of routes and locations',
    'chromium › locales.spec.ts › es without JavaScript at 320 px › es: opens the language menu and reaches every other home page',
    'chromium › locales.spec.ts › en: every section declares its language, fits narrow and zoomed viewports and passes Axe',
    'chromium › locales.spec.ts › en: changing language by keyboard keeps the query and fragment of routes and locations',
    'chromium › locales.spec.ts › en without JavaScript at 320 px › en: opens the language menu and reaches every other home page',
    'chromium › locales.spec.ts › fr: every section declares its language, fits narrow and zoomed viewports and passes Axe',
    'chromium › locales.spec.ts › fr: changing language by keyboard keeps the query and fragment of routes and locations',
    'chromium › locales.spec.ts › fr without JavaScript at 320 px › fr: opens the language menu and reaches every other home page',
    'chromium › locales.spec.ts › de: every section declares its language, fits narrow and zoomed viewports and passes Axe',
    'chromium › locales.spec.ts › de: changing language by keyboard keeps the query and fragment of routes and locations',
    'chromium › locales.spec.ts › de without JavaScript at 320 px › de: opens the language menu and reaches every other home page',
    'chromium › visual-system.spec.ts › pages widen to a 90 rem dashboard frame and stay single-column-safe',
    'chromium › visual-system.spec.ts › the footer stays anchored to the bottom of a short page',
    'chromium › visual-system.spec.ts › card prose uses the whole card while editorial prose keeps its reading measure',
    'chromium › visual-system.spec.ts › card hover motion is removed when reduced motion is preferred',
    'chromium › foundation.spec.ts › without JavaScript › ready: / offers an ordinary link to the catalogue shell',
    'chromium › foundation.spec.ts › without JavaScript › ready: /es/ offers an ordinary link to the catalogue shell',
    'chromium › route-catalogue.spec.ts › ready: / opens its accessible localized catalogue',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ announces loading, then an empty catalogue',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ recovers from a failed first page by keyboard retry',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ applies keyboard duration choices on the server',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ keeps the applied duration when retrying a failed first page',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ appends pages by keyboard and retries a failed page',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ restarts from the first page when duration changes after appending',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ keeps focus where the visitor moved it during an append',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ ignores an obsolete first page after a duration change',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ ignores an obsolete append after a duration change',
    'chromium › route-catalogue.spec.ts › ready: /rutas/ disposes pending work when leaving for the other locale',
    'chromium › route-catalogue.spec.ts › ready: /es/ opens its accessible localized catalogue',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ announces loading, then an empty catalogue',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ recovers from a failed first page by keyboard retry',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ applies keyboard duration choices on the server',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ keeps the applied duration when retrying a failed first page',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ appends pages by keyboard and retries a failed page',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ restarts from the first page when duration changes after appending',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ keeps focus where the visitor moved it during an append',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ ignores an obsolete first page after a duration change',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ ignores an obsolete append after a duration change',
    'chromium › route-catalogue.spec.ts › ready: /es/rutas/ disposes pending work when leaving for the other locale',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /rutas/ loads the map on opening and selects a marker by keyboard without leaving the list',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /rutas/ adds markers and announces pending pages during automatic loading',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /rutas/ searches the visible area only on request, keeps it for duration and resets it',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /rutas/ retries a failed area search with the applied filters',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /rutas/ removes a linked area from the area controls',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /rutas/ keeps the HTML catalogue usable when the map fails and retries it',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /es/rutas/ loads the map on opening and selects a marker by keyboard without leaving the list',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /es/rutas/ adds markers and announces pending pages during automatic loading',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /es/rutas/ searches the visible area only on request, keeps it for duration and resets it',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /es/rutas/ retries a failed area search with the applied filters',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /es/rutas/ removes a linked area from the area controls',
    'chromium › route-catalogue-map.spec.ts › desktop › ready: /es/rutas/ keeps the HTML catalogue usable when the map fails and retries it',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /rutas/ loads the map on opening and selects a marker by keyboard without leaving the list',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /rutas/ adds markers and announces pending pages during automatic loading',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /rutas/ searches the visible area only on request, keeps it for duration and resets it',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /rutas/ retries a failed area search with the applied filters',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /rutas/ removes a linked area from the area controls',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /rutas/ keeps the HTML catalogue usable when the map fails and retries it',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /es/rutas/ loads the map on opening and selects a marker by keyboard without leaving the list',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /es/rutas/ adds markers and announces pending pages during automatic loading',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /es/rutas/ searches the visible area only on request, keeps it for duration and resets it',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /es/rutas/ retries a failed area search with the applied filters',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /es/rutas/ removes a linked area from the area controls',
    'chromium › route-catalogue-map.spec.ts › 320 px › ready: /es/rutas/ keeps the HTML catalogue usable when the map fails and retries it',
  ],
  unavailable: [
    'chromium › foundation.spec.ts › unavailable: / stays home without the API and its catalogue entry shows safe feedback without diagnostics',
    'chromium › foundation.spec.ts › unavailable: /es/ stays home without the API and its catalogue entry shows safe feedback without diagnostics',
  ],
  smoke: [
    'chromium › route-catalogue-smoke.spec.ts › smoke: /rutas/ lists the owned routes of a linked area and filters four hours by keyboard',
    'chromium › route-catalogue-smoke.spec.ts › smoke: /es/rutas/ lists the owned routes of a linked area and filters four hours by keyboard',
  ],
  'detail-ready': [
    'chromium › route-detail.spec.ts › desktop › detail-ready: /rutas/ opens one route from its catalogue link and its direct URL',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /rutas/ serves facts and methodology without JavaScript, marked with their language',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /rutas/ shows route facts while the evaluation loads',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /rutas/ presents every candidate category chronologically with only supplied limits',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /rutas/ selects candidate conditions by keyboard without consulting again',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /es/rutas/ opens one route from its catalogue link and its direct URL',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /es/rutas/ serves facts and methodology without JavaScript, marked with their language',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /es/rutas/ shows route facts while the evaluation loads',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /es/rutas/ presents every candidate category chronologically with only supplied limits',
    'chromium › route-detail.spec.ts › desktop › detail-ready: /es/rutas/ selects candidate conditions by keyboard without consulting again',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /rutas/ opens one route from its catalogue link and its direct URL',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /rutas/ serves facts and methodology without JavaScript, marked with their language',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /rutas/ shows route facts while the evaluation loads',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /rutas/ presents every candidate category chronologically with only supplied limits',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /rutas/ selects candidate conditions by keyboard without consulting again',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /es/rutas/ opens one route from its catalogue link and its direct URL',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /es/rutas/ serves facts and methodology without JavaScript, marked with their language',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /es/rutas/ shows route facts while the evaluation loads',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /es/rutas/ presents every candidate category chronologically with only supplied limits',
    'chromium › route-detail.spec.ts › 320 px › detail-ready: /es/rutas/ selects candidate conditions by keyboard without consulting again',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ explains a forecast without a promoted run',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ explains a forecast without a future horizon',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ explains a horizon shorter than the route',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ keeps the facts of a route above the evaluation limit without a shorter substitute',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ recovers from a temporary evaluation failure by keyboard retry',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ shows every candidate when none is favourable',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ keeps the categories, run, consultation, warning and absences of an old partial run',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ recovers from a failed opening consultation by keyboard retry',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ shows a route withdrawn after generation as generic and unavailable',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ answers an unpublished route with the generic page and its catalogue link',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /rutas/ abandons a held consultation when leaving for the catalogue',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ explains a forecast without a promoted run',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ explains a forecast without a future horizon',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ explains a horizon shorter than the route',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ keeps the facts of a route above the evaluation limit without a shorter substitute',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ recovers from a temporary evaluation failure by keyboard retry',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ shows every candidate when none is favourable',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ keeps the categories, run, consultation, warning and absences of an old partial run',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ recovers from a failed opening consultation by keyboard retry',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ shows a route withdrawn after generation as generic and unavailable',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ answers an unpublished route with the generic page and its catalogue link',
    'chromium › route-detail-states.spec.ts › desktop › detail-ready: /es/rutas/ abandons a held consultation when leaving for the catalogue',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ explains a forecast without a promoted run',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ explains a forecast without a future horizon',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ explains a horizon shorter than the route',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ keeps the facts of a route above the evaluation limit without a shorter substitute',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ recovers from a temporary evaluation failure by keyboard retry',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ shows every candidate when none is favourable',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ keeps the categories, run, consultation, warning and absences of an old partial run',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ recovers from a failed opening consultation by keyboard retry',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ shows a route withdrawn after generation as generic and unavailable',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ answers an unpublished route with the generic page and its catalogue link',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /rutas/ abandons a held consultation when leaving for the catalogue',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ explains a forecast without a promoted run',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ explains a forecast without a future horizon',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ explains a horizon shorter than the route',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ keeps the facts of a route above the evaluation limit without a shorter substitute',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ recovers from a temporary evaluation failure by keyboard retry',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ shows every candidate when none is favourable',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ keeps the categories, run, consultation, warning and absences of an old partial run',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ recovers from a failed opening consultation by keyboard retry',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ shows a route withdrawn after generation as generic and unavailable',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ answers an unpublished route with the generic page and its catalogue link',
    'chromium › route-detail-states.spec.ts › 320 px › detail-ready: /es/rutas/ abandons a held consultation when leaving for the catalogue',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ groups Europe/Madrid days across midnight and the autumn change',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ opens a valid linked day',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ explains an expired linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ explains a malformed linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ explains a linked day when no candidate exists',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ Back restores the filtered catalogue with its pages, scroll and focus',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ visible catalogue link restores the filtered catalogue in place',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ shared and reloaded links fetch all routes and show the first table page',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /rutas/ direct detail returns to the initial catalogue of its locale',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ groups Europe/Madrid days across midnight and the autumn change',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ opens a valid linked day',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ explains an expired linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ explains a malformed linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ explains a linked day when no candidate exists',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ Back restores the filtered catalogue with its pages, scroll and focus',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ visible catalogue link restores the filtered catalogue in place',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ shared and reloaded links fetch all routes and show the first table page',
    'chromium › route-detail-navigation.spec.ts › desktop › detail-ready: /es/rutas/ direct detail returns to the initial catalogue of its locale',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ groups Europe/Madrid days across midnight and the autumn change',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ opens a valid linked day',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ explains an expired linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ explains a malformed linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ explains a linked day when no candidate exists',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ Back restores the filtered catalogue with its pages, scroll and focus',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ visible catalogue link restores the filtered catalogue in place',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ shared and reloaded links fetch all routes and show the first table page',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /rutas/ direct detail returns to the initial catalogue of its locale',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ groups Europe/Madrid days across midnight and the autumn change',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ opens a valid linked day',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ explains an expired linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ explains a malformed linked day and shows the first day',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ explains a linked day when no candidate exists',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ Back restores the filtered catalogue with its pages, scroll and focus',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ visible catalogue link restores the filtered catalogue in place',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ shared and reloaded links fetch all routes and show the first table page',
    'chromium › route-detail-navigation.spec.ts › 320 px › detail-ready: /es/rutas/ direct detail returns to the initial catalogue of its locale',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ keeps the shown result while a held refresh updates it, without duplicates or polling',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ keeps the accepted day, conditions and methodology after a failed refresh and retries by keyboard',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ replaces route facts and evaluation together when a refresh finds a new publication',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ removes facts and results and focuses the unavailable status when a refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ keeps focus where the visitor moved it when a held refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ explains the applied policy by keyboard without consulting again',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /rutas/ ignores an obsolete refresh after leaving for the catalogue',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ keeps the shown result while a held refresh updates it, without duplicates or polling',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ keeps the accepted day, conditions and methodology after a failed refresh and retries by keyboard',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ replaces route facts and evaluation together when a refresh finds a new publication',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ removes facts and results and focuses the unavailable status when a refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ keeps focus where the visitor moved it when a held refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ explains the applied policy by keyboard without consulting again',
    'chromium › route-detail-refresh.spec.ts › desktop › detail-ready: /es/rutas/ ignores an obsolete refresh after leaving for the catalogue',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ keeps the shown result while a held refresh updates it, without duplicates or polling',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ keeps the accepted day, conditions and methodology after a failed refresh and retries by keyboard',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ replaces route facts and evaluation together when a refresh finds a new publication',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ removes facts and results and focuses the unavailable status when a refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ keeps focus where the visitor moved it when a held refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ explains the applied policy by keyboard without consulting again',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /rutas/ ignores an obsolete refresh after leaving for the catalogue',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ keeps the shown result while a held refresh updates it, without duplicates or polling',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ keeps the accepted day, conditions and methodology after a failed refresh and retries by keyboard',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ replaces route facts and evaluation together when a refresh finds a new publication',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ removes facts and results and focuses the unavailable status when a refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ keeps focus where the visitor moved it when a held refresh finds the route withdrawn',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ explains the applied policy by keyboard without consulting again',
    'chromium › route-detail-refresh.spec.ts › 320 px › detail-ready: /es/rutas/ ignores an obsolete refresh after leaving for the catalogue',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /rutas/ loads cartography once on opening and draws the whole track beside the facts, zooming by keyboard',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /rutas/ keeps facts, day, conditions, methodology and refresh usable when the map fails, then retries by keyboard',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /rutas/ removes the map and its cartography work when leaving for the catalogue',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /rutas/ keeps the map for the same publication and draws the track of a replacement on its own',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /es/rutas/ loads cartography once on opening and draws the whole track beside the facts, zooming by keyboard',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /es/rutas/ keeps facts, day, conditions, methodology and refresh usable when the map fails, then retries by keyboard',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /es/rutas/ removes the map and its cartography work when leaving for the catalogue',
    'chromium › route-detail-map.spec.ts › desktop › detail-ready: /es/rutas/ keeps the map for the same publication and draws the track of a replacement on its own',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /rutas/ loads cartography once on opening and draws the whole track beside the facts, zooming by keyboard',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /rutas/ keeps facts, day, conditions, methodology and refresh usable when the map fails, then retries by keyboard',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /rutas/ removes the map and its cartography work when leaving for the catalogue',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /rutas/ keeps the map for the same publication and draws the track of a replacement on its own',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /es/rutas/ loads cartography once on opening and draws the whole track beside the facts, zooming by keyboard',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /es/rutas/ keeps facts, day, conditions, methodology and refresh usable when the map fails, then retries by keyboard',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /es/rutas/ removes the map and its cartography work when leaving for the catalogue',
    'chromium › route-detail-map.spec.ts › 320 px › detail-ready: /es/rutas/ keeps the map for the same publication and draws the track of a replacement on its own',
  ],
  'detail-smoke': [
    'chromium › route-detail-smoke.spec.ts › desktop › detail-smoke: /rutas/ selects the owned route by keyboard and reads, expands and refreshes its real evaluation',
    'chromium › route-detail-smoke.spec.ts › desktop › detail-smoke: /rutas/ reads the owned synced routes with their provenance and real evaluation',
    'chromium › route-detail-smoke.spec.ts › desktop › detail-smoke: /es/rutas/ selects the owned route by keyboard and reads, expands and refreshes its real evaluation',
    'chromium › route-detail-smoke.spec.ts › desktop › detail-smoke: /es/rutas/ reads the owned synced routes with their provenance and real evaluation',
  ],
}

/** Reads one scenario's Playwright JSON report, naming the scenario on failure. */
export async function readExecutionReport({ scenario, path }) {
  let text
  try {
    text = await readFile(path, 'utf8')
  } catch {
    throw new Error(`Scenario ${scenario} produced no Playwright JSON report; the browser run cannot be verified.`)
  }
  try {
    return JSON.parse(text)
  } catch {
    throw new Error(`Scenario ${scenario} produced a malformed Playwright JSON report; the browser run cannot be verified.`)
  }
}

function collectTests(suite, titles, tests) {
  const path = [...titles, suite.title]
  for (const spec of suite.specs ?? []) {
    for (const entry of spec.tests ?? []) {
      tests.push({ identity: [entry.projectName, ...path, spec.title].join(separator), entry })
    }
  }
  for (const child of suite.suites ?? []) {
    collectTests(child, path, tests)
  }
}

// A test passes acceptance only with one passing attempt that was expected to
// pass: a skip, failure, interruption, timeout or retry is never acceptance.
function passedOnce(entry) {
  const results = entry.results ?? []
  return entry.expectedStatus === 'passed'
    && entry.status === 'expected'
    && results.length === 1
    && results[0].status === 'passed'
}

function problems(tests, required, mode) {
  const identities = tests.map((test) => test.identity)
  const allowed = new Set(required)
  const seen = new Set()
  const duplicate = new Set()
  for (const identity of identities) {
    if (seen.has(identity)) {
      duplicate.add(identity)
    }
    seen.add(identity)
  }
  return {
    'duplicate identities': [...duplicate],
    'unexpected identities': identities.filter((identity) => !allowed.has(identity)),
    'missing identities': mode === 'full' ? required.filter((identity) => !seen.has(identity)) : [],
    'tests that did not pass exactly once': tests.filter((test) => !passedOnce(test.entry)).map((test) => test.identity),
  }
}

/**
 * Verifies one scenario report and returns the number of executed tests.
 *
 * A full run must execute exactly the scenario's required identities, each
 * passing once. A focused run may execute any subset, including none, but
 * every executed test must be known and must pass once.
 */
export function verifyScenarioReport({ scenario, report, mode, inventory = requiredInventory }) {
  const required = Object.hasOwn(inventory, scenario) ? inventory[scenario] : undefined
  if (!required) {
    throw new Error(`Unsupported E2E scenario "${scenario}"; expected one of: ${Object.keys(inventory).join(', ')}.`)
  }
  const globalErrors = (report.errors ?? []).map((error) => error.message ?? String(error))
  if (globalErrors.length > 0) {
    throw new Error(`Scenario ${scenario} reported Playwright errors:\n${globalErrors.join('\n')}`)
  }

  const tests = []
  for (const suite of report.suites ?? []) {
    collectTests(suite, [], tests)
  }
  if (mode === 'full' && tests.length === 0) {
    throw new Error(`Scenario ${scenario} executed no browser tests.`)
  }
  const found = Object.entries(problems(tests, required, mode)).filter(([, identities]) => identities.length > 0)
  if (found.length > 0) {
    const details = found.map(([kind, identities]) => `${kind}:\n  ${identities.join('\n  ')}`)
    throw new Error(`Scenario ${scenario} did not satisfy the browser test inventory.\n${details.join('\n')}`)
  }
  return { executed: tests.length }
}

/** Rejects a focused run whose filters executed no browser test at all. */
export function verifyFocusedRun(executedByScenario) {
  const total = Object.values(executedByScenario).reduce((sum, executed) => sum + executed, 0)
  if (total === 0) {
    throw new Error('Focused browser run executed no tests; check the Playwright filters passed after --.')
  }
  return total
}
