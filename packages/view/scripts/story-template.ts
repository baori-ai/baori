import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { STORY_SLOT } from '../src/data/story-file.js'

/**
 * Writes static/assets/story.html after vite build: the built page with its script, its styles and
 * its fonts inside, and the empty slot a story fills. The button and baori story both fill this one.
 */

const staticDir = fileURLToPath(new URL('../static', import.meta.url))
const fromAssets = (path: string): string => join(staticDir, path.replace(/^\//, ''))

const STYLE = /<link rel="stylesheet" crossorigin href="([^"]+)">/g
const FONT = /url\((\/assets\/[^)]+\.(woff2|ttf))\)/g
const FONT_TYPES: Readonly<Record<string, string>> = { woff2: 'font/woff2', ttf: 'font/ttf' }

const codeOf = (src: string): string =>
  readFileSync(fromAssets(src), 'utf8').replace(/<\/script/gi, '<\\/script')

/** The two script tags Vite writes into index.html, each with the attributes before its src. */
const SCRIPT_TAGS = [
  { opens: '<script src="', inlined: '<script>' },
  { opens: '<script type="module" crossorigin src="', inlined: '<script type="module">' },
] as const

/**
 * Swaps each script tag Vite wrote for its code. Vite's own output is read as exact text, never
 * filtered by a pattern, so no tag spelling is guessed at.
 */
const inlineScript = (html: string): string =>
  SCRIPT_TAGS.reduce((page, { opens, inlined }) => {
    let out = page
    for (let at = out.indexOf(opens); at !== -1; at = out.indexOf(opens, at + 1)) {
      const src = out.slice(at + opens.length, out.indexOf('"', at + opens.length))
      const tag = `${opens}${src}"></script>`
      if (!out.startsWith(tag, at)) continue
      out = `${out.slice(0, at)}${inlined}${codeOf(src)}</script>${out.slice(at + tag.length)}`
    }
    return out
  }, html)

const withFonts = (css: string): string =>
  css.replace(FONT, (_, href: string, kind: string) => {
    const font = readFileSync(fromAssets(href)).toString('base64')
    return `url(data:${FONT_TYPES[kind] ?? 'font/woff2'};base64,${font})`
  })

const inlineStyle = (html: string): string =>
  html.replace(STYLE, (_, href: string) => {
    const css = withFonts(readFileSync(fromAssets(href), 'utf8'))
    return `<style>${css.replace(/<\/style/gi, '<\\/style')}</style>`
  })

const html = inlineStyle(inlineScript(readFileSync(join(staticDir, 'index.html'), 'utf8'))).replace(
  '</body>',
  `  ${STORY_SLOT}\n  </body>`,
)

if (/(?:src|href)="\/assets\/|url\(\/assets\//.test(html)) {
  throw new Error(
    'The story template still loads a file from /assets/, so it would not open offline.',
  )
}
if (!html.includes(STORY_SLOT)) throw new Error('The story template has no slot for the story.')

const out = join(staticDir, 'assets', 'story.html')
writeFileSync(out, html)
console.log(`${out}: ${(html.length / 1024).toFixed(0)} KB`)
