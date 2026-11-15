/**
 * Required browser test identities of the location pass, as
 * "project › file › describe titles › test title", in the shape the shared
 * report verifier in scripts/e2e-execution.mjs expects. Written by hand and
 * never derived from a report: adding, renaming or removing a location
 * browser test requires changing this list in the same commit.
 */
export const locationScenario = 'location'

export const locationInventory = {
  [locationScenario]: [
    'chromium › location-fixtures.spec.ts › desktop › gl: /localizacions/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-fixtures.spec.ts › desktop › es: /es/localizaciones/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-fixtures.spec.ts › 375 px › gl: /localizacions/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-fixtures.spec.ts › 375 px › es: /es/localizaciones/ confirms a scripted coordinate and loads only local cartography',
    'chromium › location-coordinate.spec.ts › desktop › C1 gl: /localizacions/ consults a confirmed coordinate for 2, 4 and 6 hours and its days without the map',
    'chromium › location-coordinate.spec.ts › desktop › C1 es: /es/localizaciones/ consults a confirmed coordinate for 2, 4 and 6 hours and its days without the map',
    'chromium › location-coordinate.spec.ts › 375 px › C1 gl: /localizacions/ consults a confirmed coordinate for 2, 4 and 6 hours and its days without the map',
    'chromium › location-coordinate.spec.ts › 375 px › C1 es: /es/localizaciones/ consults a confirmed coordinate for 2, 4 and 6 hours and its days without the map',
    'chromium › location-availability.spec.ts › desktop › S1 gl: old partial forecast retains categories, independent conditions and provenance',
    'chromium › location-availability.spec.ts › desktop › S4 es: exhausted horizon explains the empty result and allows update',
    'chromium › location-availability.spec.ts › desktop › S5 gl: insufficient horizon recovers when a shorter duration is selected',
    'chromium › location-availability.spec.ts › 375 px › S2 es: no favourable candidate still lists every returned window',
    'chromium › location-availability.spec.ts › 375 px › S3 gl: no usable run retains point and duration and allows update',
    'chromium › location-availability.spec.ts › 375 px › S6 es: temporary failure and busy keep the selection for explicit retry',
    'chromium › location-calendar.spec.ts › 375 px › T1 gl: windows group by Madrid day across local midnight, with a crossing end date',
    'chromium › location-calendar.spec.ts › desktop › America/New_York browser › T2 es: the repeated autumn hour stays two distinct instants with their own offsets',
    'chromium › location-calendar.spec.ts › desktop › UTC browser › T3 gl: the missing spring hour is skipped, never invented',
    'chromium › location-concurrency.spec.ts › desktop › R1 gl: point B replaces pending point A, whose later answer never replaces B',
    'chromium › location-concurrency.spec.ts › desktop › R4 es: refresh keeps the previous result through failure and retry, replaces it on success, even empty, and yields to a new point',
    "chromium › location-concurrency.spec.ts › 375 px › R2 es: point B fails and is retried while A's weather never appears under B",
    "chromium › location-concurrency.spec.ts › 375 px › R3 gl: a newer duration rejects the older duration's settlement",
    'chromium › location-navigation.spec.ts › desktop › N1 gl: a direct link opens its day and sharing copies the displayed day, with a manual copy when the clipboard is denied',
    'chromium › location-navigation.spec.ts › desktop › N4 es: an unavailable linked day falls back to the first day and a response without candidates invents no date',
    'chromium › location-navigation.spec.ts › desktop › N5 es: section links keep the locale and no selection, beside canonical, hreflang and the route catalogue home',
    'chromium › location-navigation.spec.ts › 375 px › N2 es: confirmation pushes, day and duration replace, Back and Forward ask again and a plain entry revives nothing',
    'chromium › location-navigation.spec.ts › 375 px › N3 gl: invalid or missing coordinates request nothing; an invalid duration and date are explained and repaired without a new entry',
    'chromium › location-accessibility.spec.ts › desktop › K1 gl: /localizacions/ validates, consults, chooses a day, opens details and updates with the keyboard alone',
    'chromium › location-accessibility.spec.ts › desktop › K1 es: /es/localizaciones/ validates, consults, chooses a day, opens details and updates with the keyboard alone',
    'chromium › location-accessibility.spec.ts › 375 px › K1 gl: /localizacions/ validates, consults, chooses a day, opens details and updates with the keyboard alone',
    'chromium › location-accessibility.spec.ts › 375 px › K1 es: /es/localizaciones/ validates, consults, chooses a day, opens details and updates with the keyboard alone',
    'chromium › location-accessibility.spec.ts › desktop › without JavaScript › H1 gl: /localizacions/ explains the page, its sections and methodology and requests nothing',
    'chromium › location-accessibility.spec.ts › 375 px › without JavaScript › H2 es: /es/localizaciones/ explains the page, its sections and methodology and requests nothing',
    'chromium › location-search.spec.ts › desktop › Q1 gl: /localizacions/ searches a name on submission, resolves the chosen result and consults it only after confirmation',
    'chromium › location-search.spec.ts › desktop › Q1 es: /es/localizaciones/ searches a name on submission, resolves the chosen result and consults it only after confirmation',
    'chromium › location-search.spec.ts › 375 px › Q1 gl: /localizacions/ searches a name on submission, resolves the chosen result and consults it only after confirmation',
    'chromium › location-search.spec.ts › 375 px › Q1 es: /es/localizaciones/ searches a name on submission, resolves the chosen result and consults it only after confirmation',
    'chromium › location-search-failures.spec.ts › desktop › Q2 gl: ten same-name results are told apart without a default choice and an incomplete search is refined explicitly',
    'chromium › location-search-failures.spec.ts › desktop › Q5 es: an unavailable result invents no point and a failed source is retried before the chosen point is prepared',
    'chromium › location-search-failures.spec.ts › 375 px › Q3 es: complete and incomplete empty searches are told apart while refinement and coordinates stay available',
    'chromium › location-search-failures.spec.ts › 375 px › Q4 gl: busy and unavailable searches recover only on explicit retries while the confirmed weather survives',
    'chromium › location-name-concurrency.spec.ts › desktop › Q6 gl: typing revokes held search A and its late answer never replaces search B',
    'chromium › location-name-concurrency.spec.ts › desktop › Q9 es: editing the search withdraws the pending resolution and named association while fields and weather stay',
    'chromium › location-name-concurrency.spec.ts › 375 px › Q7 es: choice B replaces pending resolution A and wins after A settles, without consulting',
    'chromium › location-name-concurrency.spec.ts › 375 px › Q8 gl: a manual coordinate edit withdraws the pending resolution and only the edited point is confirmed',
    'chromium › location-map.spec.ts › desktop › M1 gl: /localizacions/ prepares a point on the activated map and consults it only after confirmation',
    'chromium › location-map.spec.ts › desktop › M1 es: /es/localizaciones/ prepares a point on the activated map and consults it only after confirmation',
    'chromium › location-map.spec.ts › 375 px › M1 gl: /localizacions/ prepares a point on the activated map and consults it only after confirmation',
    'chromium › location-map.spec.ts › 375 px › M1 es: /es/localizaciones/ prepares a point on the activated map and consults it only after confirmation',
  ],
}
