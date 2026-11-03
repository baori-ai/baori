import type { Readable } from 'node:stream'
import { setTimeout as sleep } from 'node:timers/promises'

export { EventEmitter } from 'node:events'

export async function drain(stream: Readable): Promise<void> {
  await sleep(10)
  stream.resume()
}
