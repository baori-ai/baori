import { namedIn, type HeldContexts } from './held-contexts.js'
import { dropRoute, type Fields, type holdRoute } from '../messages.js'

/** What the front answers a hold or a drop with. */
export interface HeldAnswer {
  readonly status: 200 | 400
  readonly body: string
}

const notHeld = JSON.stringify({
  error: {
    message:
      'The context was not held: it needs a run, a digest and a JSON object text whose SHA-256 is that digest. The guard sends the full context on each call instead.',
    retryable: false,
  },
})

/** The answer to a call naming a context the front does not hold: the guard sends it again. */
export const contextUnknown: string = JSON.stringify({ contextUnknown: true })

/** Holds or drops a run's context. A context whose text does not match its digest is refused. */
export function answerHeld(
  route: typeof holdRoute | typeof dropRoute,
  body: Fields,
  held: HeldContexts,
): HeldAnswer {
  if (route === dropRoute) {
    if (typeof body.run === 'string') held.drop(body.run)
    return { status: 200, body: '{}' }
  }
  if (held.hold(body)) return { status: 200, body: JSON.stringify({ held: true }) }
  return { status: 400, body: notHeld }
}

/** The call with its full context: the held one it names laid under its own, or undefined when none is held. */
export function withHeldContext(body: Fields, held: HeldContexts): Fields | undefined {
  const named = namedIn(body)
  if (named === undefined) return body
  const context = held.joined(named, body.context)
  if (context === undefined) return undefined
  const rest: Record<string, unknown> = { ...body }
  delete rest.held
  return { ...rest, context }
}
