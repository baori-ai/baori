const TOKEN = /(--[a-z0-9-]+):\s*([^;]+);/g
const FONT_URL = /url\('([^']+\.woff2)'\)/g
const OFF_ORIGIN = /https?:|\bsrc=|<script|@import|javascript:|url\(\s*['"]?\/\//i
const DOC_TOKEN_ROW = /^\| `(--[a-z0-9-]+)` \| ([^|]+?) \|/gm
const DOC_COLOR_ROW = /^\| (well|sandstone|water|marigold|sindoor) \| (#[0-9A-Fa-f]{6}) \|/gm
const DOC_DURATION_ROW = /^\| (fast|normal|slow) \| (\d+ms) \|/gm

export type Theme = 'light' | 'dark'

export const tokensIn = (css: string): Map<string, string> =>
  new Map([...css.matchAll(TOKEN)].map(([, name = '', value = '']) => [name, value.trim()]))

const luminance = (hex: string): number => {
  const channels = [1, 3, 5].map((at) => Number.parseInt(hex.slice(at, at + 2), 16) / 255)
  const [red = 0, green = 0, blue = 0] = channels.map((channel) =>
    channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4,
  )
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue
}

export const contrast = (one: string, other: string): number => {
  const [high = 0, low = 0] = [luminance(one), luminance(other)].sort((a, b) => b - a)
  return (high + 0.05) / (low + 0.05)
}

/** The hex a token comes to in a theme, following var() and light-dark(). */
export const resolve = (tokens: Map<string, string>, name: string, theme: Theme): string => {
  const value = tokens.get(name)
  if (value === undefined) throw new Error(`no token ${name}`)
  const pair = /^light-dark\(([^,]+),\s*(.+)\)$/.exec(value)
  const chosen = pair ? ((theme === 'light' ? pair[1] : pair[2]) ?? '') : value
  const reference = /^var\((--[a-z0-9-]+)\)$/.exec(chosen.trim())
  const target = reference?.[1]
  return target === undefined ? chosen.trim() : resolve(tokens, target, theme)
}

export const docDrift = (doc: string, css: string): string[] => {
  const tokens = tokensIn(css)
  const rows: [string, string][] = [
    ...[...doc.matchAll(DOC_COLOR_ROW)].map(([, name = '', hex = '']): [string, string] => [
      `--color-${name}`,
      hex,
    ]),
    ...[...doc.matchAll(DOC_DURATION_ROW)].map(([, name = '', value = '']): [string, string] => [
      `--duration-${name}`,
      value,
    ]),
    ...[...doc.matchAll(DOC_TOKEN_ROW)].map(([, name = '', value = '']): [string, string] => [
      name,
      value,
    ]),
  ]
  return rows
    .filter(([name, value]) => tokens.get(name) !== value)
    .map(([name, value]) => `${name}: the doc says ${value}, tokens.css ${tokens.get(name) ?? '-'}`)
}

export const fontProblems = (css: string, exists: (relative: string) => boolean): string[] =>
  [...css.matchAll(FONT_URL)].flatMap(([, url = '']) => {
    const license = url.replace(/-latin-.*$/, '-OFL.txt')
    return [
      ...(exists(url) ? [] : [`missing font ${url}`]),
      ...(exists(license) ? [] : [`missing license ${license}`]),
    ]
  })

export const fontUrls = (css: string): string[] =>
  [...css.matchAll(FONT_URL)].map(([, url = '']) => url)

export const reachesOut = (text: string): boolean => OFF_ORIGIN.test(text)

const TEXT_TOKENS = ['text', 'muted', 'accent', 'attention', 'danger']
const CANVASES = ['background', 'surface']
const THEMES: Theme[] = ['light', 'dark']

const pairsOf = (theme: Theme): [Theme, string, string][] =>
  CANVASES.flatMap((canvas) =>
    TEXT_TOKENS.map((text): [Theme, string, string] => [theme, text, canvas]),
  )

export const lowContrastPairs = (css: string, floor = 4.5): string[] => {
  const tokens = tokensIn(css)
  return THEMES.flatMap(pairsOf)
    .filter(([theme, text, canvas]) => {
      const front = resolve(tokens, `--color-${text}`, theme)
      return contrast(front, resolve(tokens, `--color-${canvas}`, theme)) < floor
    })
    .map(([theme, text, canvas]) => `${theme}: ${text} on ${canvas}`)
}
