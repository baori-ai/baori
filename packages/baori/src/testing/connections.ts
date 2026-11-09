import { useFakes } from '../worker/sealed/connections.js'

/**
 * Makes this.connection() reach the given clients when a test calls a tool's run() directly, the
 * way the worker reaches the exports of app/fakes. A name not given is refused, never sent.
 */
export function useConnections(clients: Readonly<Record<string, unknown>>): void {
  useFakes(new Map(Object.entries(clients)))
}
