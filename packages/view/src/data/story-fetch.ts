import { readStory, STORY_ID, type StoryData } from './story-file.js'

export const STORY_REFUSAL = 'This is a story file: it tells one recorded run and starts nothing.'

export interface StoryAnswer {
  readonly status: number
  readonly body: string
  readonly type: string
}

type Route = (story: StoryData, name: string, url: URL) => StoryAnswer

const JSON_TYPE = 'application/json'

const json = (value: unknown): StoryAnswer => ({
  status: 200,
  body: JSON.stringify(value),
  type: JSON_TYPE,
})

const refused: StoryAnswer = {
  status: 403,
  body: JSON.stringify({ error: STORY_REFUSAL }),
  type: JSON_TYPE,
}

const agentRow = ({ agent, plan }: StoryData) => ({
  agent,
  digest: 'story',
  ...(plan.title === undefined ? {} : { title: plan.title }),
  ...(plan.module === undefined ? {} : { module: plan.module }),
})

const eventsFrom = (story: StoryData, url: URL): StoryAnswer => {
  const from = Number(url.searchParams.get('from') ?? '0')
  const frames = story.events
    .filter(({ seq }) => (seq ?? 0) >= from)
    .map((event) => `data: ${JSON.stringify(event)}\n\n`)
  return { status: 200, body: frames.join(''), type: 'text/event-stream' }
}

const ROUTES: readonly (readonly [RegExp, Route])[] = [
  [
    /^\/api\/agents$/,
    (story) => json({ agents: [agentRow(story)], mode: 'story', allowRemote: false }),
  ],
  [
    /^\/api\/agents\/([^/]+)$/,
    (story, name) =>
      name === story.agent ? json({ ...agentRow(story), plan: story.plan, samples: [] }) : refused,
  ],
  [/^\/api\/runs$/, (story) => json({ runs: [story.run] })],
  [
    /^\/api\/runs\/([^/]+)$/,
    (story, name) =>
      name === story.run.id
        ? json({ run: { id: name, status: story.run.state, agent: story.agent }, plan: story.plan })
        : refused,
  ],
  [
    /^\/api\/runs\/([^/]+)\/events$/,
    (story, name, url) => (name === story.run.id ? eventsFrom(story, url) : refused),
  ],
  [/^\/api\/approvals$/, () => json({ approvals: [] })],
  [/^\/api\/parked$/, () => json({ parked: [] })],
]

/** The guard's answer, read from the story, to one request the view makes; nothing else is answered. */
export const storyAnswer = (story: StoryData, method: string, address: string): StoryAnswer => {
  if (method !== 'GET') return refused
  const url = new URL(address, 'http://story.invalid')
  for (const [pattern, route] of ROUTES) {
    const found = pattern.exec(url.pathname)
    if (found !== null) return route(story, decodeURIComponent(found[1] ?? ''), url)
  }
  return refused
}

const addressOf = (input: RequestInfo | URL): string => {
  if (typeof input === 'string') return input
  return input instanceof URL ? input.href : input.url
}

/** A fetch that answers from one story, so the view tells it with no guard and no network. */
export const storyFetch =
  (story: StoryData) =>
  (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const answer = storyAnswer(story, init?.method ?? 'GET', addressOf(input))
    return Promise.resolve(
      new Response(answer.body, {
        status: answer.status,
        headers: { 'content-type': answer.type },
      }),
    )
  }

/** A page that holds a story answers its own requests from it; the story, or none for the live view. */
export const tellFromPage = (page: Pick<Document, 'getElementById'>): StoryData | undefined => {
  const story = readStory(page.getElementById(STORY_ID)?.textContent)
  if (story !== undefined) globalThis.fetch = storyFetch(story)
  return story
}
