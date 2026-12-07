import type { Page } from 'playwright'

/**
 * Waits for every transition and every finite animation on the page to end, so a check reads the settled page: under
 * reduced motion a card fades in rather than rises, and a contrast read mid-fade would judge a blend nobody sees.
 */
export const motionSettled = (page: Page): Promise<unknown> =>
  page.evaluate(async () => {
    const moving = document
      .getAnimations()
      .filter(
        (one) =>
          one instanceof CSSTransition ||
          (one instanceof CSSAnimation && one.effect?.getComputedTiming().iterations !== Infinity),
      )
    await Promise.allSettled(moving.map(({ finished }) => finished))
  })
