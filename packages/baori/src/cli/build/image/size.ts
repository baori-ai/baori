/** The default image size ceiling: a small runtime image plus a modest agent sits well under this. */
export const defaultMaxImageMb = 500

const bytesPerMb = 1024 * 1024

/** How the ceiling is chosen: the flag wins, then the config, then the default. */
export interface CeilingChoice {
  readonly flagMb?: number | undefined
  readonly configMb?: number | undefined
}

/** The size ceiling in MB. A flag or config value of zero or less means no ceiling. */
export function resolveMaxImageMb({ flagMb, configMb }: CeilingChoice): number {
  const chosen = flagMb ?? configMb ?? defaultMaxImageMb
  if (chosen <= 0) return Number.POSITIVE_INFINITY
  return chosen
}

const asMb = (bytes: number): number => Math.round(bytes / bytesPerMb)

/**
 * The warning line when a built image of this many bytes is over the ceiling, or nothing at or under
 * it. It names the actual size and the limit; it never fails the build.
 */
export function imageSizeWarning(bytes: number, maxMb: number): string | undefined {
  if (!Number.isFinite(maxMb)) return undefined
  const actual = asMb(bytes)
  if (actual <= maxMb) return undefined
  return `the image is ${String(actual)} MB, over the ${String(maxMb)} MB limit; shrink it or raise --max-image-mb`
}
