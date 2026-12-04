import { useEffect, useRef, useState, type ReactElement } from 'react'

import { readMessage, UNREACHABLE_AFTER_MS, type PaneTheme } from '../../state/pane/bridge.js'

export interface PaneProps {
  /** The runtime pane address the shell frames, on the runtime origin. */
  readonly src: string
  /** The full-page sign-in on the runtime origin the person falls back to when the pane does not answer. */
  readonly fullPage: string
  /** Egret's product origin, the one origin a message is read from. */
  readonly origin: string
  /** The theme to pass in; system follows prefers-color-scheme. */
  readonly theme?: PaneTheme
  /** Whether the person asked for less motion; when undefined the device setting is followed. */
  readonly reducedMotion?: boolean
}

/** The worded unreachable state: it reads honestly and never shows a blank frame. */
const UNREACHABLE_WORDS =
  'The sign-in panel did not load. Open the full sign-in page to continue; nothing has been signed in.'

/** PANE_TITLE names the frame for a screen reader, so an assistive-technology user knows what it is. */
const PANE_TITLE = 'Console sign-in'

/**
 * Pane frames the console sign-in inside Egret's shell. It waits for the pane's ready within five seconds; if none
 * comes it shows a named, worded unreachable state and sends the person to the full-page sign-in on the runtime
 * origin, moving focus to that link, so it fails closed and never shows a blank frame.
 */
export function Pane({ src, fullPage, origin, theme, reducedMotion }: PaneProps): ReactElement {
  const [ready, setReady] = useState(false)
  const [unreachable, setUnreachable] = useState(false)
  const fallback = useRef<HTMLAnchorElement>(null)

  useEffect(() => {
    const onMessage = (event: MessageEvent): void => {
      if (event.origin !== origin) return
      if (readMessage(event.data)?.kind === 'ready') setReady(true)
    }
    globalThis.addEventListener('message', onMessage)
    const timer = globalThis.setTimeout(() => {
      setUnreachable(true)
    }, UNREACHABLE_AFTER_MS)
    return () => {
      globalThis.removeEventListener('message', onMessage)
      globalThis.clearTimeout(timer)
    }
  }, [origin])

  useEffect(() => {
    if (unreachable && !ready) fallback.current?.focus()
  }, [unreachable, ready])

  if (unreachable && !ready) {
    return (
      <main className="pane pane-unreachable" aria-labelledby="pane-title">
        <h1 id="pane-title">{PANE_TITLE}</h1>
        <p>{UNREACHABLE_WORDS}</p>
        <a ref={fallback} href={fullPage}>
          Open the full sign-in page
        </a>
      </main>
    )
  }
  return <iframe className="pane" title={PANE_TITLE} src={paneSource(src, theme, reducedMotion)} />
}

/** paneSource passes the theme and the motion preference into the pane address, with no business content. */
const paneSource = (src: string, theme?: PaneTheme, reducedMotion?: boolean): string => {
  const at = new URL(src, globalThis.location.origin)
  if (theme !== undefined) at.searchParams.set('theme', theme)
  if (reducedMotion !== undefined) at.searchParams.set('motion', reducedMotion ? 'reduced' : 'full')
  return `${at.pathname}${at.search}`
}
