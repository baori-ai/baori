import type { Event } from '../steps/Event.js'
import { spokenDuration } from './durations.js'
import type { Otherwise } from './nodes.js'
import { TimeVerbs } from './TimeVerbs.js'

/** A class that is an event a flow can wait for. */
export type EventClass = new () => Event

/** A waitFor that gives the run to a team when the event does not come. */
export type HandOver = Otherwise & { readonly action: 'handover' }

/** What a waitFor does when the event does not come within its time. */
export interface WaitForOptions {
  /** How long to wait, as a duration such as '30s', '24h' or '7d'. Left out, it is deadlines.webhook (24h). */
  readonly within?: string
  /** fail stops the run, continue goes on without the event, or a hand-over gives the run to a team. */
  readonly otherwise: 'fail' | 'continue' | HandOver
}

const failure = (otherwise: WaitForOptions['otherwise']): Otherwise => {
  if (otherwise === 'fail') return { action: 'stop' }
  if (otherwise === 'continue') return { action: 'continue' }
  return otherwise
}

/** The verbs that wait for something outside: an event that arrives within a time. */
export class EventVerbs<C, W> extends TimeVerbs<C, W> {
  /** Blocks until the event arrives; when it does not within the time, the otherwise decides. */
  waitFor(event: EventClass, options: WaitForOptions): W {
    const { within } = options
    const time =
      within === undefined ? {} : { within: { code: within, words: spokenDuration(within) } }
    return this.addLine({
      kind: 'step',
      target: event,
      otherwise: failure(options.otherwise),
      ...time,
    }).retype<W>()
  }
}
