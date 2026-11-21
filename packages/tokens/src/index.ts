/** The two themes a Baori UI can pin. With neither pinned, the theme follows the reader's color-scheme. */
export const themes = ['light', 'dark'] as const

/** One of the two themes. */
export type Theme = (typeof themes)[number]

/** The import path of the stylesheet holding every token. */
export const tokenSheet = '@baori/tokens/tokens.css'

/** How one theme is pinned: the stylesheet to import, and the root attribute or the class that selects it. */
export interface ThemePin {
  readonly sheet: string
  readonly attribute: 'data-theme'
  readonly value: Theme
  readonly className: string
}

/** The pin of one theme. */
export const themePin = (theme: Theme): ThemePin => ({
  sheet: `@baori/tokens/themes/${theme}.css`,
  attribute: 'data-theme',
  value: theme,
  className: `baori-theme-${theme}`,
})
