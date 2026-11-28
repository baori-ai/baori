import type { Plan } from '@baori/contract'

import type { FakeEntry } from '../testing/registry.js'

/** The routes the guard calls once a request has passed the front's own checks. */
export const callRoutes = [
  '/map',
  '/condition',
  '/execute',
  '/fake',
  '/output',
  '/reconcile',
  '/check',
] as const

export type CallRoute = (typeof callRoutes)[number]

/** The route the guard tells the front what a memory or search line did on, outside a live run. */
export const reportRoute = '/report'

/** The routes the guard hands the front a run's context on once, and drops a run's contexts on (FR-18). */
export const holdRoute = '/context'
export const dropRoute = '/context/drop'

/** The routes the front answers itself, with no child. */
export type FrontRoute = typeof reportRoute | typeof holdRoute | typeof dropRoute

/** The part of a memory or knowledge line a /map call asks for: what .about, .with or .for reads. */
export const mapParts = ['about', 'with', 'for'] as const

export type MapPart = (typeof mapParts)[number]

/** A JSON object off the wire. */
export type Fields = Readonly<Record<string, unknown>>

/** What the front sends the child once it has said hello. */
export interface StartMessage {
  readonly start: {
    readonly root: string
    /** The project on disk when root is the worker's snapshot of it. */
    readonly origin?: string
    readonly plans: readonly Plan[]
    readonly fakes: readonly FakeEntry[]
    readonly host?: true
  }
}

/** The route the front asks the fake host on: one member of one fake connection. */
export const connectionRoute = '/connection'

/** Every route the front sends a sealed process: a call route, or the fake host's own. */
export type ChildRoute = CallRoute | typeof connectionRoute

/** What a tool's process asks the front to pass to the fake host. */
export interface AskMessage {
  readonly ask: {
    readonly seq: number
    readonly connection: string
    readonly member: string
    readonly args: readonly unknown[]
  }
}

/** What the front tells a tool's process back: the fake's JSON value, or why there is none. */
export interface ToldMessage {
  readonly told: { readonly seq: number; readonly value?: unknown; readonly failure?: string }
}

/** One call the front hands to the child. */
export interface CallMessage {
  readonly id: number
  readonly route: CallRoute
  readonly body: Fields
}

/** A failure the guard may read: on a write it means nothing happened. */
export interface StatedFailure {
  readonly message: string
  readonly retryable: boolean
}

/** What the child answers a call with. */
export interface ReplyMessage {
  readonly id: number
  readonly answer?: Fields
  readonly stated?: StatedFailure
  readonly noAnswer?: true
}

/** What the child says as it starts. */
export interface StartingMessage {
  readonly hello?: true
  readonly heard?: true
  readonly ready?: true
  readonly refused?: { readonly code: string; readonly message: string }
}

/** How a call came out, as the front reads it. */
export type Settled =
  | { readonly kind: 'answer'; readonly fields: Fields }
  | { readonly kind: 'stated'; readonly failure: StatedFailure }
  | { readonly kind: 'none' }
