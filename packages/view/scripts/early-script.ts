import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { build } from 'vite'

/**
 * Builds src/look-early.ts into one classic script under static/assets with its content hash in the name, and loads
 * it first in the head of static/index.html by script src. The guard's page policy allows only same-origin files, so
 * the script that pins the theme and the motion before first paint can never be inline.
 */

const root = fileURLToPath(new URL('..', import.meta.url))
const staticDir = join(root, 'static')
const NAME = 'look-early'

/** The tag the page loads the pre-paint script with, first in its head. */
const earlyTag = (src: string): string => `<script src="${src}"></script>`

const withEarlyScript = (html: string, src: string): string =>
  html.replace(/<meta charset="utf-8" \/>\n/, (charset) => `${charset}    ${earlyTag(src)}\n`)

const built = await build({
  configFile: false,
  logLevel: 'warn',
  build: {
    write: false,
    emptyOutDir: false,
    minify: true,
    lib: { entry: join(root, 'src', `${NAME}.ts`), formats: ['iife'], name: 'baoriLook' },
  },
})

const outputs = Array.isArray(built) ? built : [built]
const chunk = outputs
  .flatMap((output) => ('output' in output ? output.output : []))
  .find((part) => part.type === 'chunk')
if (chunk?.type !== 'chunk') throw new Error('The pre-paint script did not build.')

const hash = createHash('sha256').update(chunk.code).digest('hex').slice(0, 8)
const file = `${NAME}-${hash}.js`
writeFileSync(join(staticDir, 'assets', file), chunk.code)
const index = join(staticDir, 'index.html')
const page = readFileSync(index, 'utf8')
const early = withEarlyScript(page, `/assets/${file}`)
if (early === page)
  throw new Error('index.html has no charset line to load the pre-paint script after.')
writeFileSync(index, early)
console.log(`static/assets/${file}: ${String(chunk.code.length)} bytes, loaded first in index.html`)
