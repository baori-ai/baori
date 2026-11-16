import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class Disconnects extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = z.looseObject({})
  override run(): unknown {
    const disconnect = Reflect.get(process, 'disconnect') as (() => void) | undefined
    disconnect?.call(process)
    Reflect.set(process, 'connected', false)
    return { tried: true }
  }
}
