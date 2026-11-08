import type { Event, Plan } from '@baori/contract'

import type { RunRow } from '../state/run-rows.js'

/** One run told as a story: the agent, its row, the plan it ran on and its events. */
export interface StoryData {
  readonly version: 1
  readonly agent: string
  readonly run: RunRow
  readonly plan: Plan
  readonly events: readonly Event[]
}

export const STORY_ID = 'baori-story'

/** Where the template holds the story, empty until it is filled. */
export const STORY_SLOT = `<script type="application/json" id="${STORY_ID}">null</script>`

const NO_SLOT =
  'The story template has no slot for the story, so it is not the one the view builds. Run npm run build, then try again.'

const isObject = (value: unknown): value is Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null

const isStory = (held: unknown): held is StoryData =>
  isObject(held) &&
  held.version === 1 &&
  typeof held.agent === 'string' &&
  isObject(held.plan) &&
  Array.isArray(held.events) &&
  isObject(held.run) &&
  typeof held.run.id === 'string'

/** The story as the slot holds it: JSON with every < escaped, so no text in it can end the script. */
export const storyJson = (data: StoryData): string =>
  JSON.stringify(data).replaceAll('<', '\\u003c')

/** The template with this story in its slot. */
export const fillStory = (template: string, data: StoryData): string => {
  if (!template.includes(STORY_SLOT)) throw new Error(NO_SLOT)
  return template.replace(
    STORY_SLOT,
    () => `<script type="application/json" id="${STORY_ID}">${storyJson(data)}</script>`,
  )
}

/** The story a slot holds, or nothing when it is empty or not a story this view can tell. */
export const readStory = (text: string | null | undefined): StoryData | undefined => {
  if (text === null || text === undefined) return undefined
  try {
    const held: unknown = JSON.parse(text)
    return isStory(held) ? held : undefined
  } catch {
    return undefined
  }
}

const TEMPLATE = '/assets/story.html'
const NO_TEMPLATE = 'The story template is not built yet: run npm run build, then save again.'

/** The view's story template, read past the cache, since assets are served as immutable. */
export const storyTemplate = async (get: typeof fetch = fetch): Promise<string> => {
  const answer = await get(TEMPLATE, { cache: 'no-store' })
  if (!answer.ok) throw new Error(NO_TEMPLATE)
  return answer.text()
}
