export const Other = ({ api }: { api: { fetch: (u: string) => void; sendBeacon: (u: string) => void } }) => {
  api.fetch('/a')
  api.sendBeacon('/a')
  return null
}
