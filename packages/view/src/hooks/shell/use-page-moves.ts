import { useEffect, useEffectEvent, useRef } from 'react'

import { documentTitle, type PageId } from '../../state/shell/pages.js'
import type { StoryModel } from '../use-story.js'

/** The title element of each page, focused when the page opens so a screen reader hears the change. */
const PAGE_TITLE = 'data-page-title'

/** Puts focus on the title of a page. */
export const focusTitle = (page: PageId): void => {
  document.querySelector<HTMLElement>(`[${PAGE_TITLE}="${page}"]`)?.focus()
}

/**
 * On a page change: the tab's title names the page, focus moves to its title, and a story playing in the Living view
 * pauses where it is, to stay paused there until the person presses Play.
 */
export function usePageMoves(page: PageId, story: StoryModel, replay: boolean): void {
  const before = useRef<PageId>(page)
  const pause = useEffectEvent((): void => {
    if (replay && story.playing === true) story.toggle()
  })
  useEffect(() => {
    document.title = documentTitle(page)
    if (before.current === page) return
    before.current = page
    if (page !== 'living-view') pause()
    focusTitle(page)
  }, [page])
}
