/**
 * The typed shell-to-pane message protocol. The shell (Egret's page) and the framed console pane pass only a closed
 * set of messages that carry no business content and no credential, so Egret's page never handles the customer's data
 * or a working credential. Every message the pane reads is checked against this closed set, and anything else is
 * dropped.
 */

/** PANE_PATH is the framed console pane page the guard serves, the one page Egret's product origin may frame. */
export const PANE_PATH = '/console/pane'

/** The kinds a shell-to-pane message may be, a closed set. */
export const PANE_MESSAGE_KINDS = [
  'ready',
  'height',
  'route',
  'language',
  'theme',
  'count',
  'unreachable',
] as const

type PaneMessageKind = (typeof PANE_MESSAGE_KINDS)[number]

/** The themes the pane follows; system means it follows prefers-color-scheme. */
export type PaneTheme = 'light' | 'dark' | 'system'

/** One shell-to-pane message: a kind and at most a number, a path or a small token, never a name, a value or a key. */
export interface PaneMessage {
  kind: PaneMessageKind
  height?: number
  count?: number
  route?: string
  language?: string
  theme?: PaneTheme
  reducedMotion?: boolean
}

/** How long the shell waits for the pane's ready before it shows the unreachable state and offers the full page. */
export const UNREACHABLE_AFTER_MS = 5000

/** A language token is letters and a hyphen only, such as en or pt-br, so it can carry no business content. */
const LANGUAGE = /^[a-z]{2,3}(-[a-z]{2,4})?$/

/** A route is a path on the runtime origin only: it starts with a single slash and names no host, scheme or query. */
const isRoute = (value: unknown): value is string =>
  typeof value === 'string' &&
  value.startsWith('/') &&
  !value.startsWith('//') &&
  !value.includes('\\') &&
  !value.includes('?') &&
  !value.includes('#') &&
  !value.includes(':')

const isCount = (value: unknown): value is number =>
  typeof value === 'number' && Number.isInteger(value) && value >= 0 && value <= 9999

const isHeight = (value: unknown): value is number =>
  typeof value === 'number' && Number.isInteger(value) && value >= 0 && value <= 100000

const isTheme = (value: unknown): value is PaneTheme =>
  value === 'light' || value === 'dark' || value === 'system'

/** The field each kind is allowed to carry, so a message of a kind with any other field is refused. */
const ALLOWED: Readonly<Record<PaneMessageKind, readonly string[]>> = {
  ready: [],
  height: ['height'],
  route: ['route'],
  language: ['language'],
  theme: ['theme', 'reducedMotion'],
  count: ['count'],
  unreachable: [],
}

const CHECK: Readonly<Record<string, (value: unknown) => boolean>> = {
  height: isHeight,
  count: isCount,
  route: isRoute,
  theme: isTheme,
  language: (value) => typeof value === 'string' && LANGUAGE.test(value),
  reducedMotion: (value) => typeof value === 'boolean',
}

const holds = (record: Record<string, unknown>, field: string): boolean =>
  CHECK[field]?.(record[field]) ?? false

/**
 * readMessage is the canary on the channel: it gives back a message only when it is one of the closed kinds and
 * carries only that kind's allowed field with a safe value, and otherwise gives nothing, so a hostile script cannot
 * read or plant business content or a credential over the channel.
 */
export const readMessage = (data: unknown): PaneMessage | undefined => {
  if (typeof data !== 'object' || data === null) return undefined
  const record = data as Record<string, unknown>
  const kind = record.kind
  if (typeof kind !== 'string' || !(PANE_MESSAGE_KINDS as readonly string[]).includes(kind))
    return undefined
  const allowed = ALLOWED[kind as PaneMessageKind]
  const fields = Object.keys(record).filter((name) => name !== 'kind')
  if (fields.length > allowed.length || fields.some((name) => !allowed.includes(name)))
    return undefined
  if (allowed.some((field) => !holds(record, field))) return undefined
  const message: PaneMessage = { kind: kind as PaneMessageKind }
  for (const field of allowed) Object.assign(message, { [field]: record[field] })
  return message
}

/** carriesSecret says a message would carry business content or a credential, so the channel must refuse it. */
export const carriesSecret = (data: unknown): boolean => readMessage(data) === undefined

/** What a framed pane can do in this browser: keep its own cookies, and offer a passkey. */
export interface PaneAbilities {
  readonly cookies: boolean
  readonly passkeys: boolean
}

/**
 * paneNeedsFullPage says sign-in or step-up cannot finish inside the frame, because the browser blocks the pane's
 * cookies or offers no passkey there, as iPhone Safari and mail apps' browsers may, so the pane offers the full page.
 */
export const paneNeedsFullPage = (abilities: PaneAbilities): boolean =>
  !abilities.cookies || !abilities.passkeys

/** The words of the pane's offer to open the full page. */
export const FULL_PAGE_WORDS = {
  offer: 'This browser cannot sign you in inside Egret. Open the console in a new tab to continue.',
  open: 'Open in a new tab',
} as const

/**
 * fullPageAddress is the full page on the runtime's own origin that signs the person in and returns them to the same
 * route afterwards. It carries a route only, never a credential.
 */
export const fullPageAddress = (route: string): string => {
  const back = isRoute(route) ? route : '/'
  return `/console/sign-in/start?return=${encodeURIComponent(back)}`
}
