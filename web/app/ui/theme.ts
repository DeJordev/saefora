/** Storage key for the visitor's visual theme preference (and nothing else). */
export const THEME_STORAGE_KEY = 'saefora-theme'

export type ThemePreference = 'system' | 'light' | 'dark'

const themeOrder: readonly ThemePreference[] = ['system', 'light', 'dark']

/**
 * Inline head snippet executed before first paint so returning visitors with a
 * saved light or dark choice never experience a flash of the wrong scheme.
 */
export const themeInitScript = `(function(){try{var v=localStorage.getItem('${THEME_STORAGE_KEY}');if(v==='light'||v==='dark'){document.documentElement.dataset.theme=v;}}catch(_e){}})();`

function isThemePreference(value: unknown): value is ThemePreference {
  return value === 'system' || value === 'light' || value === 'dark'
}

/**
 * Reads the persisted theme preference, falling back to `'system'` when unset,
 * malformed, or when `localStorage` is blocked (e.g. strict private browsing).
 */
export function readThemePreference(): ThemePreference {
  try {
    if (typeof window === 'undefined' || typeof window.localStorage === 'undefined') {
      return 'system'
    }
    const stored = window.localStorage.getItem(THEME_STORAGE_KEY)
    return isThemePreference(stored) ? stored : 'system'
  } catch {
    return 'system'
  }
}

/**
 * Applies the preference to `<html data-theme>` (`'system'` removes the override
 * so CSS `prefers-color-scheme` decides) and persists it to `localStorage` when
 * permitted.
 */
export function applyThemePreference(preference: ThemePreference): void {
  if (typeof document !== 'undefined') {
    if (preference === 'system') {
      delete document.documentElement.dataset.theme
    } else {
      document.documentElement.dataset.theme = preference
    }
  }
  try {
    if (typeof window === 'undefined' || typeof window.localStorage === 'undefined') {
      return
    }
    if (preference === 'system') {
      window.localStorage.removeItem(THEME_STORAGE_KEY)
    } else {
      window.localStorage.setItem(THEME_STORAGE_KEY, preference)
    }
  } catch {
    // Blocked localStorage degrades cleanly to in-memory preference.
  }
}

/** Advances the theme preference in deterministic `system -> light -> dark` order. */
export function cycleThemePreference(current: ThemePreference): ThemePreference {
  const index = themeOrder.indexOf(current)
  return themeOrder[(index + 1) % themeOrder.length]!
}
