import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'

import { storyNoTemplate } from '../../errors/story/story-errors.js'
import { viewBundle } from '../dev/view-bundle.js'
import type { Io } from '../io.js'
import { readRun, type StoryRead } from './story-read.js'

/** What baori story was asked for. */
export interface StoryFlags {
  readonly run: string
  /** The View link baori dev printed: where its guard answers. */
  readonly url: string
  readonly out?: string
}

const SLOT_ID = 'baori-story'
const SLOT = `<script type="application/json" id="${SLOT_ID}">null</script>`

/** The view's story template: player, styles and fonts in one page, with an empty slot. */
export const storyTemplate = (bundleOf: () => string | undefined = viewBundle): string => {
  const bundle = bundleOf()
  const file = bundle === undefined ? undefined : join(bundle, 'assets', 'story.html')
  if (file === undefined || !existsSync(file)) throw storyNoTemplate()
  const template = readFileSync(file, 'utf8')
  if (!template.includes(SLOT)) throw storyNoTemplate()
  return template
}

/** The template with the run in its slot, every < escaped, as the view's Save the story writes it. */
const filledStory = (template: string, read: StoryRead): string => {
  const json = JSON.stringify({ version: 1, ...read }).replaceAll('<', '\\u003c')
  return template.replace(
    SLOT,
    () => `<script type="application/json" id="${SLOT_ID}">${json}</script>`,
  )
}

/** baori story: one ended run on fakes as a file that tells it offline with a double-click. */
export async function storyCommand(
  flags: StoryFlags,
  io: Io,
  template: () => string = storyTemplate,
): Promise<number> {
  const page = template()
  const read = await readRun(flags.url.replace(/\/+$/, ''), flags.run)
  const out = resolve(io.cwd, flags.out ?? `${read.agent}-story-${flags.run}.html`)
  const html = filledStory(page, read)
  writeFileSync(out, html)
  const size = (Buffer.byteLength(html) / 1024).toFixed(0)
  io.out(
    `Wrote ${out}: the story of run ${flags.run}, ${size} KB. It opens offline with a double-click.`,
  )
  return 0
}
