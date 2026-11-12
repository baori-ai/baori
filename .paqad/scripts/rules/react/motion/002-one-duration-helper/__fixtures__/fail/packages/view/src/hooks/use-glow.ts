export const glowMs = (element: Element): number =>
  Number.parseFloat(getComputedStyle(element).getPropertyValue('--duration-glow'))

export const name = 'glow'

export const twice = (value: number): number => value * 2
