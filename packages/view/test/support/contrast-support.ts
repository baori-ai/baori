import type { Locator } from 'playwright'

const channel = (value: number): number => {
  const part = value / 255
  return part <= 0.03928 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4
}

/** The parts of a computed `rgb()` or `rgba()` colour: red, green, blue and alpha. */
export const rgbaOf = (colour: string): readonly [number, number, number, number] => {
  const [r = 0, g = 0, b = 0, a = 1] = (/rgba?\(([^)]+)\)/.exec(colour)?.[1] ?? '')
    .split(/[\s,/]+/)
    .filter((part) => part !== '')
    .map(Number)
  return [r, g, b, a]
}

const luminance = (colour: string): number => {
  const [r, g, b] = rgbaOf(colour)
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

/** The WCAG contrast ratio of two opaque computed colours. */
export const contrastOf = (one: string, other: string): number => {
  const [high, low] = [luminance(one), luminance(other)].sort((a, b) => b - a) as [number, number]
  return (high + 0.05) / (low + 0.05)
}

/** A part's own text colour and background colour, and the lowest opacity on its way up to the page. */
export const paintOf = (
  part: Locator,
): Promise<{ readonly color: string; readonly background: string; readonly opacity: number }> =>
  part.evaluate((element) => {
    let opacity = 1
    for (let at: Element | null = element; at !== null; at = at.parentElement) {
      opacity = Math.min(opacity, Number(getComputedStyle(at).opacity))
    }
    const style = getComputedStyle(element)
    return { color: style.color, background: style.backgroundColor, opacity }
  })
