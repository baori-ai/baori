import type { Event } from '@baori/contract'

import { isLiveOnly } from '../state/stream/text.js'
import type { Clock } from './clock.js'
import { fetchSource } from './fetch-source.js'
import { keyHold } from './key-hold.js'

export const RETRY_MS = 2000

export interface StreamSource {
  onmessage: ((message: { readonly data: string }) => void) | null
  onerror: (() => void) | null
  onopen: (() => void) | null
  readonly close: () => void
}

export interface StreamListener {
  readonly onEvent: (event: Event) => void
  readonly onGone: () => void
  readonly onBack: () => void
}

export interface StreamPlace {
  readonly url: string
  readonly from: number
  readonly clock: Clock
  readonly make?: (url: string) => StreamSource
}

const realSource = (url: string): StreamSource => fetchSource(url, keyHold().current())
const isLast = ({ type }: Event): boolean => type === 'RUN_FINISHED' || type === 'RUN_ERROR'

/**
 * The one live stream of the page. It closes itself on the run's last event, since a browser
 * reconnect there would wait forever. When the guard goes it says so, and retries from the last seq.
 */
export function openStream(place: StreamPlace, listener: StreamListener): () => void {
  const make = place.make ?? realSource
  let next = place.from
  let source: StreamSource | undefined
  let cancelRetry: (() => void) | undefined
  let gone = false
  const close = (): void => {
    source?.close()
    source = undefined
    cancelRetry?.()
  }
  const connect = (): void => {
    const opened = make(`${place.url}?from=${String(next)}`)
    source = opened
    opened.onopen = () => {
      if (gone) listener.onBack()
      gone = false
    }
    opened.onmessage = ({ data }) => {
      const event = JSON.parse(data) as Event
      if (!isLiveOnly(event)) next = (event.seq ?? next) + 1
      listener.onEvent(event)
      if (isLast(event)) close()
    }
    opened.onerror = () => {
      opened.close()
      if (!gone) listener.onGone()
      gone = true
      cancelRetry = place.clock.after(RETRY_MS, connect)
    }
  }
  connect()
  return close
}

/** Reads a finished run's stored events to its last one, for a replay. */
export function readStored(place: StreamPlace): Promise<readonly Event[]> {
  return new Promise((resolve, reject) => {
    const events: Event[] = []
    const make = place.make ?? realSource
    const opened = make(`${place.url}?from=${String(place.from)}`)
    opened.onmessage = ({ data }) => {
      const event = JSON.parse(data) as Event
      events.push(event)
      if (isLast(event)) {
        opened.close()
        resolve(events)
      }
    }
    opened.onerror = () => {
      opened.close()
      reject(new Error('The stored events of this run could not be read.'))
    }
  })
}
