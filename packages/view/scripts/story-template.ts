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

const SCRIPT = /<script type="module" crossorigin src="([^"]+)"><\/script[^>]*>/g
const STYLE = /<link rel="stylesheet" crossorigin href="([^"]+)">/g
const CLASSIC = /<script src="([^"]+)"><\/script[^>]*>/g
const FONT = /url\((\/assets\/[^)]+\.(woff2|ttf))\)/g
const FONT_TYPES: Readonly<Record<string, string>> = { woff2: 'font/woff2', ttf: 'font/ttf' }

const codeOf = (src: string): string =>
  readFileSync(fromAssets(src), 'utf8').replace(/<\/script/gi, '<\\/script')

const inlineScript = (html: string): string =>
  html
    .replace(CLASSIC, (_, src: string) => `<script>${codeOf(src)}</script>`)
    .replace(SCRIPT, (_, src: string) => `<script type="module">${codeOf(src)}</script>`)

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
