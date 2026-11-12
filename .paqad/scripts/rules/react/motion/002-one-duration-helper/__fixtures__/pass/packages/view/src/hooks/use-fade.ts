import { durationMs } from '../data/duration.js'

export const fadeMs = (element: Element): number =>
  durationMs(getComputedStyle(element).getPropertyValue('--duration-fade'))

export const gap = (element: Element): number =>
  Number.parseFloat(getComputedStyle(element).getPropertyValue('--space-gap'))
