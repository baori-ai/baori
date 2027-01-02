import type { Locator, Page } from 'playwright'

/**
 * Brings the page to rest: what moves once lands, and every endless animation holds where it is. A paused page clock
 * stops the story but not these: the light on a line and the breath of a step play on in real time. A browser that
 * draws without a graphics card, as WebKit does on Linux, draws the whole stage again for each of their frames.
 */
const comesToRest = (page: Page): Promise<void> =>
  page.evaluate(async () => {
    const landing: Promise<Animation>[] = []
    for (const one of document.getAnimations()) {
      if (one.playState !== 'running') continue
      if (one.effect?.getComputedTiming().iterations === Infinity) one.pause()
      else landing.push(one.finished)
    }
    await Promise.allSettled(landing)
  })

/**
 * Clicks with the real mouse on a page whose story stands still. A click waits for frames, to see that the control is
 * at rest and to hear that the page took the mouse. On a busy machine the loops make one frame take up to 3 seconds,
 * and the few frames of one click then pass its limit.
 */
export const clicks = async (page: Page, control: Locator): Promise<void> => {
  await control.waitFor()
  await comesToRest(page)
  await control.click()
}
