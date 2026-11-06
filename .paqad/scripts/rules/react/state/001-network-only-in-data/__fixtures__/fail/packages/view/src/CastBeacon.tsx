export const CastBeacon = () => {
  ;(navigator as any)['sendBeacon']('/c')
  return null
}
