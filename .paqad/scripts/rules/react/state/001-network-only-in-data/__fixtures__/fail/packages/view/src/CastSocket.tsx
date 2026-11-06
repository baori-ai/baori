export const CastSocket = () => {
  new (globalThis as any).WebSocket('ws://x')
  return null
}
